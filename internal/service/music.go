package service

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"log"
	"time"

	"nexus/internal/domain/music"
	"nexus/pkg/validation"
)

// audioHeaderWindow — сколько первых байт нужно, чтобы узнать формат по
// сигнатуре: самой длинной (RIFF…WAVE, ftyp) хватает 12.
const audioHeaderWindow = 16

// MusicService бизнес-логика музыки: проверка плейлистов и треков
// владельца, файлы с квотой.
type MusicService struct {
	repo    music.Repository
	storage music.Storage
	quota   int64
}

func NewMusicService(repo music.Repository, storage music.Storage, quota int64) *MusicService {
	return &MusicService{repo: repo, storage: storage, quota: quota}
}

func (s *MusicService) List(ctx context.Context, ownerID string, filter music.ListFilter) ([]*music.Summary, error) {
	return s.repo.List(ctx, ownerID, filter)
}

func (s *MusicService) Get(ctx context.Context, ownerID string, id music.TrackID) (*music.Track, error) {
	return s.repo.Get(ctx, ownerID, id)
}

func (s *MusicService) Create(ctx context.Context, ownerID string, dto music.CreateTrackDTO) (*music.Track, error) {
	dto.Normalize()
	if err := dto.Validate(); err != nil {
		return nil, err
	}
	if err := s.requirePlaylists(ctx, ownerID, dto.PlaylistIDs); err != nil {
		return nil, err
	}
	t := music.NewTrack(ownerID, dto)
	if err := s.repo.Create(ctx, t); err != nil {
		return nil, err
	}
	logMusic("track created", ownerID, string(t.ID))
	return s.repo.Get(ctx, ownerID, t.ID)
}

func (s *MusicService) Update(ctx context.Context, ownerID string, id music.TrackID, dto music.UpdateTrackDTO) (*music.Track, error) {
	dto.Normalize()
	if err := dto.Validate(); err != nil {
		return nil, err
	}
	t, err := s.repo.Get(ctx, ownerID, id)
	if err != nil {
		return nil, err
	}
	if dto.PlaylistIDs != nil {
		if err := s.requirePlaylists(ctx, ownerID, *dto.PlaylistIDs); err != nil {
			return nil, err
		}
		t.PlaylistIDs = *dto.PlaylistIDs
	}
	if dto.Title != nil {
		t.Title = *dto.Title
	}
	if dto.Artist != nil {
		t.Artist = *dto.Artist
	}
	if dto.Album != nil {
		t.Album = *dto.Album
	}
	if dto.Links != nil {
		t.Links = *dto.Links
	}
	if dto.Lyrics != nil {
		t.Lyrics = *dto.Lyrics
		t.HasLyrics = t.Lyrics != ""
	}
	if dto.Note != nil {
		t.Note = *dto.Note
	}
	if dto.Favorite != nil {
		t.Favorite = *dto.Favorite
	}
	if dto.Year.Set {
		t.Year = dto.Year.Value
	}
	if dto.TrackNo.Set {
		t.TrackNo = dto.TrackNo.Value
	}
	if dto.DurationMs.Set {
		t.DurationMs = dto.DurationMs.Value
	}
	t.UpdatedAt = time.Now().UTC()
	if err := s.repo.Update(ctx, t, dto.PlaylistIDs != nil); err != nil {
		return nil, err
	}
	logMusic("track updated", ownerID, string(t.ID))
	return s.repo.Get(ctx, ownerID, t.ID)
}

func (s *MusicService) MarkPlayed(ctx context.Context, ownerID string, id music.TrackID) error {
	return s.repo.MarkPlayed(ctx, ownerID, id)
}

// Delete идемпотентен, как у библиотеки: фронт удаляет оптимистично.
func (s *MusicService) Delete(ctx context.Context, ownerID string, id music.TrackID) error {
	keys, err := s.repo.Delete(ctx, ownerID, id)
	if errors.Is(err, music.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	s.deleteObjects(ctx, keys...)
	logMusic("track deleted", ownerID, string(id))
	return nil
}

// ── Файлы ───────────────────────────────────────────────────────────────────

// UploadAudio ставит аудио трека вместо прежнего. Тело не читается в
// память: формат определяется по первым байтам, остальное потоком уходит в
// S3. Content-Type берется из сигнатуры, а не от клиента.
func (s *MusicService) UploadAudio(ctx context.Context, ownerID string, id music.TrackID, up music.Upload) (*music.Track, error) {
	switch {
	case up.Size > music.MaxAudioBytes:
		return nil, music.ErrFileTooLarge
	case up.Size == 0:
		return nil, validation.New("file", "Файл пустой")
	}
	if up.DurationMs != nil && *up.DurationMs < 0 {
		return nil, validation.New("duration_ms", "Ожидается целое число не меньше нуля")
	}
	if _, err := s.repo.Get(ctx, ownerID, id); err != nil {
		return nil, err
	}

	br := bufio.NewReaderSize(up.Reader, audioHeaderWindow)
	head, err := br.Peek(audioHeaderWindow)
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	contentType := sniffAudio(head)
	if contentType == "" {
		return nil, validation.New("file", "Нужен аудиофайл: MP3, M4A, AAC, OGG, Opus, FLAC, WAV или WebM")
	}

	f := music.NewFile(ownerID, id, music.KindAudio, contentType, up.Size)
	if err := s.replaceFile(ctx, f, br, up.DurationMs); err != nil {
		return nil, err
	}
	logMusic("audio uploaded", ownerID, string(id))
	return s.repo.Get(ctx, ownerID, id)
}

// UploadCover — JPEG или PNG; клиент заранее ужимает обложку, так что
// хватает общих для картинок пределов readImage.
func (s *MusicService) UploadCover(ctx context.Context, ownerID string, id music.TrackID, r io.Reader) (*music.Track, error) {
	if _, err := s.repo.Get(ctx, ownerID, id); err != nil {
		return nil, err
	}
	data, format, problem, err := readImage(r)
	if err != nil {
		return nil, err
	}
	if problem != "" {
		return nil, validation.New("file", "Обложка: "+problem)
	}
	f := music.NewFile(ownerID, id, music.KindCover, "image/"+format, int64(len(data)))
	if err := s.replaceFile(ctx, f, bytes.NewReader(data), nil); err != nil {
		return nil, err
	}
	logMusic("cover uploaded", ownerID, string(id))
	return s.repo.Get(ctx, ownerID, id)
}

// replaceFile: квота → байты в хранилище → строка в базе → удаление
// прежних байт. Сбой между записью байт и базы оставляет новый объект
// сиротой — его удаляем сразу.
func (s *MusicService) replaceFile(ctx context.Context, f *music.File, r io.Reader, durationMs *int) error {
	if err := s.checkQuota(ctx, f.OwnerID, f.TrackID, f.Kind, f.Size); err != nil {
		return err
	}
	if err := s.storage.Put(ctx, f.StorageKey, r); err != nil {
		return err
	}
	old, err := s.repo.ReplaceFile(ctx, f, durationMs)
	if err != nil {
		s.deleteObjects(ctx, f.StorageKey)
		return err
	}
	if old != nil {
		s.deleteObjects(ctx, old.StorageKey)
	}
	return nil
}

func (s *MusicService) OpenFile(ctx context.Context, ownerID string, id music.TrackID, kind music.FileKind) (*music.File, *music.Track, io.ReadSeekCloser, error) {
	t, err := s.repo.Get(ctx, ownerID, id)
	if err != nil {
		return nil, nil, nil, err
	}
	f, err := s.repo.GetFile(ctx, ownerID, id, kind)
	if err != nil {
		return nil, nil, nil, err
	}
	rc, err := s.storage.Get(ctx, f.StorageKey)
	if err != nil {
		return nil, nil, nil, err
	}
	return f, t, rc, nil
}

// DeleteFile — отсутствующий файл не ошибка, как и удаление трека.
func (s *MusicService) DeleteFile(ctx context.Context, ownerID string, id music.TrackID, kind music.FileKind) (*music.Track, error) {
	f, err := s.repo.DeleteFile(ctx, ownerID, id, kind)
	switch {
	case errors.Is(err, music.ErrFileNotFound):
	case err != nil:
		return nil, err
	default:
		s.deleteObjects(ctx, f.StorageKey)
		logMusic(string(kind)+" deleted", ownerID, string(id))
	}
	return s.repo.Get(ctx, ownerID, id)
}

func (s *MusicService) Usage(ctx context.Context, ownerID string) (*music.Usage, error) {
	used, err := s.repo.UsedBytes(ctx, ownerID)
	if err != nil {
		return nil, err
	}
	return &music.Usage{Used: used, Limit: s.quota}, nil
}

// checkQuota — поместится ли файл size вместо прежнего того же вида. Две
// загрузки разом могут вдвоем чуть превысить предел: квота — защита от
// случайного «залить гигабайт», а не учет до байта (как у библиотеки).
func (s *MusicService) checkQuota(ctx context.Context, ownerID string, trackID music.TrackID, kind music.FileKind, size int64) error {
	used, err := s.repo.UsedBytes(ctx, ownerID)
	if err != nil {
		return err
	}
	old, err := s.repo.GetFile(ctx, ownerID, trackID, kind)
	switch {
	case errors.Is(err, music.ErrFileNotFound):
	case err != nil:
		return err
	default:
		used -= old.Size
	}
	if used+size > s.quota {
		return music.ErrQuotaExceeded
	}
	return nil
}

// deleteObjects удаляет байты, на которые база уже не ссылается. Сбой — не
// ошибка запроса: запись удалена, а осиротевший объект виден в логе.
func (s *MusicService) deleteObjects(ctx context.Context, keys ...string) {
	for _, key := range keys {
		if err := s.storage.Delete(context.WithoutCancel(ctx), key); err != nil {
			log.Printf("music: orphaned storage object: %v", err)
		}
	}
}

// ── Плейлисты ───────────────────────────────────────────────────────────────

func (s *MusicService) ListPlaylists(ctx context.Context, ownerID string) ([]*music.Playlist, error) {
	return s.repo.ListPlaylists(ctx, ownerID)
}

func (s *MusicService) GetPlaylist(ctx context.Context, ownerID string, id music.PlaylistID) (*music.PlaylistDetail, error) {
	return s.repo.GetPlaylist(ctx, ownerID, id)
}

func (s *MusicService) CreatePlaylist(ctx context.Context, ownerID string, dto music.CreatePlaylistDTO) (*music.Playlist, error) {
	dto.Normalize()
	if err := dto.Validate(); err != nil {
		return nil, err
	}
	p := music.NewPlaylist(ownerID, dto)
	if err := s.repo.CreatePlaylist(ctx, p); err != nil {
		return nil, err
	}
	return p, nil
}

func (s *MusicService) UpdatePlaylist(ctx context.Context, ownerID string, id music.PlaylistID, dto music.UpdatePlaylistDTO) (*music.PlaylistDetail, error) {
	dto.Normalize()
	if err := dto.Validate(); err != nil {
		return nil, err
	}
	p, err := s.repo.GetPlaylist(ctx, ownerID, id)
	if err != nil {
		return nil, err
	}
	if dto.Name != nil {
		p.Name = *dto.Name
	}
	if dto.Description != nil {
		p.Description = *dto.Description
	}
	if dto.Color != nil {
		p.Color = *dto.Color
	}
	p.UpdatedAt = time.Now().UTC()
	if err := s.repo.UpdatePlaylist(ctx, &p.Playlist); err != nil {
		return nil, err
	}
	return p, nil
}

func (s *MusicService) DeletePlaylist(ctx context.Context, ownerID string, id music.PlaylistID) error {
	if err := s.repo.DeletePlaylist(ctx, ownerID, id); err != nil && !errors.Is(err, music.ErrPlaylistNotFound) {
		return err
	}
	return nil
}

func (s *MusicService) AddToPlaylist(ctx context.Context, ownerID string, id music.PlaylistID, dto music.AddTracksDTO) (*music.PlaylistDetail, error) {
	dto.Normalize()
	if err := dto.Validate(); err != nil {
		return nil, err
	}
	if err := s.requireTracks(ctx, ownerID, dto.TrackIDs); err != nil {
		return nil, err
	}
	if err := s.repo.AddToPlaylist(ctx, ownerID, id, dto.TrackIDs, dto.Position); err != nil {
		return nil, err
	}
	return s.repo.GetPlaylist(ctx, ownerID, id)
}

func (s *MusicService) ReorderPlaylist(ctx context.Context, ownerID string, id music.PlaylistID, ids []music.TrackID) (*music.PlaylistDetail, error) {
	if err := music.ValidateOrder(ids); err != nil {
		return nil, err
	}
	if err := s.repo.ReorderPlaylist(ctx, ownerID, id, ids); err != nil {
		return nil, err
	}
	return s.repo.GetPlaylist(ctx, ownerID, id)
}

// RemoveFromPlaylist — трека в плейлисте уже нет — не ошибка.
func (s *MusicService) RemoveFromPlaylist(ctx context.Context, ownerID string, id music.PlaylistID, trackID music.TrackID) (*music.PlaylistDetail, error) {
	if err := s.repo.RemoveFromPlaylist(ctx, ownerID, id, trackID); err != nil {
		return nil, err
	}
	return s.repo.GetPlaylist(ctx, ownerID, id)
}

// requirePlaylists — все ли ids — плейлисты владельца. Чужой или удаленный
// — ошибка поля, а не молчаливый пропуск.
func (s *MusicService) requirePlaylists(ctx context.Context, ownerID string, ids []music.PlaylistID) error {
	if len(ids) == 0 {
		return nil
	}
	n, err := s.repo.CountPlaylists(ctx, ownerID, ids)
	if err != nil {
		return err
	}
	if n != len(ids) {
		return validation.New("playlist_ids", "Плейлист не найден — обновите страницу")
	}
	return nil
}

func (s *MusicService) requireTracks(ctx context.Context, ownerID string, ids []music.TrackID) error {
	n, err := s.repo.CountTracks(ctx, ownerID, ids)
	if err != nil {
		return err
	}
	if n != len(ids) {
		return validation.New("track_ids", "Трек не найден — обновите страницу")
	}
	return nil
}

// sniffAudio — тип аудио по сигнатуре; "" — не аудио или формат, который
// браузеры не играют.
func sniffAudio(head []byte) string {
	switch {
	case bytes.HasPrefix(head, []byte("ID3")):
		// ID3v2 бывает и перед AAC, но на практике это MP3
		return "audio/mpeg"
	case bytes.HasPrefix(head, []byte("fLaC")):
		return "audio/flac"
	case bytes.HasPrefix(head, []byte("OggS")):
		return "audio/ogg"
	case bytes.HasPrefix(head, []byte{0x1A, 0x45, 0xDF, 0xA3}):
		return "audio/webm"
	case len(head) >= 12 && bytes.Equal(head[:4], []byte("RIFF")) && bytes.Equal(head[8:12], []byte("WAVE")):
		return "audio/wav"
	case len(head) >= 8 && bytes.Equal(head[4:8], []byte("ftyp")):
		return "audio/mp4"
	case len(head) >= 2 && head[0] == 0xFF && head[1]&0xE0 == 0xE0:
		// кадр MPEG: биты слоя 00 — это ADTS (AAC), иначе MP3
		if head[1]&0x06 == 0 {
			return "audio/aac"
		}
		return "audio/mpeg"
	}
	return ""
}

// logMusic — модифицирующие операции. Названия треков в лог не идут.
func logMusic(action, ownerID, trackID string) {
	log.Printf("music %s owner_id=%s track_id=%s", action, ownerID, trackID)
}
