// Package music — личная музыка: треки с загруженным аудио и/или ссылками
// на сервисы, слова (текст или LRC), плейлисты с ручным порядком. Файлы
// лежат в том же S3, что и «Диск», но в «Диске» не видны и в его место не
// входят — у музыки своя квота.
package music

import (
	"crypto/rand"
	"errors"
	"fmt"
	"time"
)

type (
	TrackID    string
	PlaylistID string
	FileID     string
)

// Color метка плейлиста — та же палитра, что у проектов и полок.
type Color string

const DefaultColor Color = "blue"

// FileKind — аудио трека или его обложка; у трека не больше одного каждого.
type FileKind string

const (
	KindAudio FileKind = "audio"
	KindCover FileKind = "cover"
)

// Перечисления для валидатора: те же списки стоят в тегах DTO (dto.go) и в
// CHECK миграции 000011. Новое значение нужно добавить во все три места.
const (
	sortRule = "oneof=added title artist played"
	hasRule  = "oneof=file link lyrics"
)

const (
	// MaxAudioBytes — один аудиофайл. Совпадает с client_max_body_size
	// общей локации nexus на gateway: больше nginx все равно не пропустит.
	MaxAudioBytes = 100 << 20
	// MaxLinks и MaxLinkLabel — ссылки лежат в JSONB, CHECK-ами их не
	// выразить, поэтому только здесь.
	MaxLinks     = 10
	MaxLinkLabel = 100
)

var (
	// ErrNotFound трека нет либо он чужой — снаружи неразличимо (IDOR).
	ErrNotFound         = errors.New("music: track not found")
	ErrPlaylistNotFound = errors.New("music: playlist not found")
	ErrFileNotFound     = errors.New("music: file not found")
	// ErrPlaylistNameTaken название плейлиста уже занято у владельца.
	ErrPlaylistNameTaken = errors.New("music: playlist name taken")
	// ErrQuotaExceeded файлы владельца не помещаются в квоту.
	ErrQuotaExceeded = errors.New("music: quota exceeded")
	// ErrFileTooLarge аудио больше MaxAudioBytes.
	ErrFileTooLarge = errors.New("music: file too large")
	// ErrOrderMismatch новый порядок плейлиста — не перестановка его
	// треков: кто-то успел добавить или убрать трек в другой вкладке.
	ErrOrderMismatch = errors.New("music: playlist order mismatch")
)

// Link ссылка на трек в стороннем сервисе. Подпись необязательна: значок и
// название сервиса фронт определяет по домену.
type Link struct {
	URL   string `json:"url"`
	Label string `json:"label"`
}

// FileInfo что клиенту нужно знать о файле: id меняется при каждой замене,
// поэтому годится и как ETag, и как ключ кеша в адресе. ContentType нужен
// плееру — проверить, умеет ли браузер этот формат.
type FileInfo struct {
	ID          FileID    `json:"id"`
	Size        int64     `json:"size"`
	ContentType string    `json:"content_type"`
	CreatedAt   time.Time `json:"created_at"`
}

// Summary трек в списке — без слов и заметки: слова бывают до 50 000
// символов, а таблице нужен только признак, что они есть.
type Summary struct {
	ID           TrackID      `json:"id"`
	OwnerID      string       `json:"-"`
	Title        string       `json:"title"`
	Artist       string       `json:"artist"`
	Album        string       `json:"album"`
	Year         *int         `json:"year"`
	TrackNo      *int         `json:"track_no"`
	DurationMs   *int         `json:"duration_ms"`
	Links        []Link       `json:"links"`
	Favorite     bool         `json:"favorite"`
	HasLyrics    bool         `json:"has_lyrics"`
	PlayCount    int          `json:"play_count"`
	LastPlayedAt *time.Time   `json:"last_played_at"`
	PlaylistIDs  []PlaylistID `json:"playlist_ids"`
	File         *FileInfo    `json:"file"`
	Cover        *FileInfo    `json:"cover"`
	CreatedAt    time.Time    `json:"created_at"`
	UpdatedAt    time.Time    `json:"updated_at"`
}

// Track трек целиком.
type Track struct {
	Summary
	Lyrics string `json:"lyrics"`
	Note   string `json:"note"`
}

// CoverRef обложка трека для коллажа плейлиста.
type CoverRef struct {
	TrackID TrackID `json:"track_id"`
	CoverID FileID  `json:"cover_id"`
}

type Playlist struct {
	ID          PlaylistID `json:"id"`
	OwnerID     string     `json:"-"`
	Name        string     `json:"name"`
	Description string     `json:"description"`
	Color       Color      `json:"color"`
	Tracks      int        `json:"tracks"`
	DurationMs  int64      `json:"duration_ms"`
	// Covers — обложки первых треков (до 4) для коллажа.
	Covers    []CoverRef `json:"covers"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
}

// PlaylistDetail плейлист с треками по порядку.
type PlaylistDetail struct {
	Playlist
	Items []*Summary `json:"items"`
}

// File строка music_files. Байты — в хранилище под StorageKey.
type File struct {
	ID          FileID
	TrackID     TrackID
	OwnerID     string
	Kind        FileKind
	ContentType string
	Size        int64
	StorageKey  string
	CreatedAt   time.Time
}

// Usage сколько места заняли аудио и обложки владельца.
type Usage struct {
	Used  int64 `json:"used"`
	Limit int64 `json:"limit"`
}

func NewTrack(ownerID string, dto CreateTrackDTO) *Track {
	now := time.Now().UTC()
	return &Track{
		Summary: Summary{
			ID:          TrackID(newID()),
			OwnerID:     ownerID,
			Title:       dto.Title,
			Artist:      dto.Artist,
			Album:       dto.Album,
			Year:        dto.Year,
			TrackNo:     dto.TrackNo,
			DurationMs:  dto.DurationMs,
			Links:       dto.Links,
			Favorite:    dto.Favorite,
			HasLyrics:   dto.Lyrics != "",
			PlaylistIDs: dto.PlaylistIDs,
			CreatedAt:   now,
			UpdatedAt:   now,
		},
		Lyrics: dto.Lyrics,
		Note:   dto.Note,
	}
}

func NewPlaylist(ownerID string, dto CreatePlaylistDTO) *Playlist {
	now := time.Now().UTC()
	return &Playlist{
		ID:          PlaylistID(newID()),
		OwnerID:     ownerID,
		Name:        dto.Name,
		Description: dto.Description,
		Color:       *dto.Color,
		Covers:      []CoverRef{},
		CreatedAt:   now,
		UpdatedAt:   now,
	}
}

func NewFile(ownerID string, trackID TrackID, kind FileKind, contentType string, size int64) *File {
	id := FileID(newID())
	return &File{
		ID:          id,
		TrackID:     trackID,
		OwnerID:     ownerID,
		Kind:        kind,
		ContentType: contentType,
		Size:        size,
		// id в ключе: замена файла пишет новый объект, а старый удаляется
		// после коммита — слушатель старой версии не получит половину новой
		StorageKey: fmt.Sprintf("music/%s/%s/%s", ownerID, trackID, id),
		CreatedAt:  time.Now().UTC(),
	}
}

// Info — сведения о файле для карточки трека.
func (f *File) Info() *FileInfo {
	return &FileInfo{ID: f.ID, Size: f.Size, ContentType: f.ContentType, CreatedAt: f.CreatedAt}
}

// Extension — расширение файла при скачивании по типу, который сервис
// определил по содержимому.
func Extension(contentType string) string {
	switch contentType {
	case "audio/mpeg":
		return ".mp3"
	case "audio/mp4":
		return ".m4a"
	case "audio/aac":
		return ".aac"
	case "audio/ogg":
		return ".ogg"
	case "audio/flac":
		return ".flac"
	case "audio/wav":
		return ".wav"
	case "audio/webm":
		return ".webm"
	}
	return ""
}

func newID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}
