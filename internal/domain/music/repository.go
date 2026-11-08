package music

import (
	"context"
	"io"
)

// Repository хранилище треков, плейлистов и сведений о файлах. Везде фильтр
// по владельцу: чужое — «не найдено», а не «запрещено».
type Repository interface {
	List(ctx context.Context, ownerID string, filter ListFilter) ([]*Summary, error)
	Get(ctx context.Context, ownerID string, id TrackID) (*Track, error)
	// CountTracks — сколько из ids — треки владельца.
	CountTracks(ctx context.Context, ownerID string, ids []TrackID) (int, error)
	// Create и Update пишут трек вместе с плейлистами одной транзакцией:
	// в новые плейлисты трек встает в конец.
	Create(ctx context.Context, t *Track) error
	// Update с playlists false плейлисты трека не трогает.
	Update(ctx context.Context, t *Track, playlists bool) error
	// MarkPlayed — +1 к счетчику прослушиваний; updated_at не меняется.
	MarkPlayed(ctx context.Context, ownerID string, id TrackID) error
	// Delete удаляет трек со строками файлов и местами в плейлистах и
	// возвращает ключи объектов хранилища, которые теперь можно удалить.
	Delete(ctx context.Context, ownerID string, id TrackID) ([]string, error)

	GetFile(ctx context.Context, ownerID string, trackID TrackID, kind FileKind) (*File, error)
	// ReplaceFile ставит файл трека вместо прежнего того же вида и
	// возвращает прежний (nil — его не было). Новое аудио пишет
	// длительность durationMs, если она известна.
	ReplaceFile(ctx context.Context, f *File, durationMs *int) (*File, error)
	// DeleteFile удаляет строку файла и возвращает ее; ErrFileNotFound —
	// файла нет.
	DeleteFile(ctx context.Context, ownerID string, trackID TrackID, kind FileKind) (*File, error)
	// UsedBytes — сколько байт занимают файлы владельца.
	UsedBytes(ctx context.Context, ownerID string) (int64, error)

	ListPlaylists(ctx context.Context, ownerID string) ([]*Playlist, error)
	GetPlaylist(ctx context.Context, ownerID string, id PlaylistID) (*PlaylistDetail, error)
	// CountPlaylists — сколько из ids — плейлисты владельца.
	CountPlaylists(ctx context.Context, ownerID string, ids []PlaylistID) (int, error)
	// CreatePlaylist и UpdatePlaylist — ErrPlaylistNameTaken, если
	// название занято.
	CreatePlaylist(ctx context.Context, p *Playlist) error
	UpdatePlaylist(ctx context.Context, p *Playlist) error
	// DeletePlaylist убирает плейлист, сами треки остаются.
	DeletePlaylist(ctx context.Context, ownerID string, id PlaylistID) error
	// AddToPlaylist вставляет треки владельца с места position (nil — в
	// конец), пропуская уже стоящие.
	AddToPlaylist(ctx context.Context, ownerID string, id PlaylistID, trackIDs []TrackID, position *int) error
	// ReorderPlaylist ставит треки в порядке ids; ErrOrderMismatch — ids не
	// перестановка текущего состава.
	ReorderPlaylist(ctx context.Context, ownerID string, id PlaylistID, ids []TrackID) error
	RemoveFromPlaylist(ctx context.Context, ownerID string, id PlaylistID, trackID TrackID) error
}

// Storage байты аудио и обложек.
type Storage interface {
	Put(ctx context.Context, path string, r io.Reader) error
	Get(ctx context.Context, path string) (io.ReadSeekCloser, error)
	Delete(ctx context.Context, path string) error
}

// Upload загруженный аудиофайл: размер известен заранее — multipart уже на
// диске или в памяти, — поэтому квота проверяется до записи в хранилище.
type Upload struct {
	Reader io.Reader
	Size   int64
	// DurationMs — длительность, которую посчитал клиент (по тегам или
	// <audio>); сервер аудио не разбирает. nil — не передано.
	DurationMs *int
}

// Service бизнес-логика музыки.
type Service interface {
	List(ctx context.Context, ownerID string, filter ListFilter) ([]*Summary, error)
	Get(ctx context.Context, ownerID string, id TrackID) (*Track, error)
	Create(ctx context.Context, ownerID string, dto CreateTrackDTO) (*Track, error)
	Update(ctx context.Context, ownerID string, id TrackID, dto UpdateTrackDTO) (*Track, error)
	MarkPlayed(ctx context.Context, ownerID string, id TrackID) error
	Delete(ctx context.Context, ownerID string, id TrackID) error

	UploadAudio(ctx context.Context, ownerID string, id TrackID, up Upload) (*Track, error)
	UploadCover(ctx context.Context, ownerID string, id TrackID, r io.Reader) (*Track, error)
	// OpenFile — файл и его байты; закрыть ReadSeekCloser — забота вызывающего.
	OpenFile(ctx context.Context, ownerID string, id TrackID, kind FileKind) (*File, *Track, io.ReadSeekCloser, error)
	DeleteFile(ctx context.Context, ownerID string, id TrackID, kind FileKind) (*Track, error)
	Usage(ctx context.Context, ownerID string) (*Usage, error)

	ListPlaylists(ctx context.Context, ownerID string) ([]*Playlist, error)
	GetPlaylist(ctx context.Context, ownerID string, id PlaylistID) (*PlaylistDetail, error)
	CreatePlaylist(ctx context.Context, ownerID string, dto CreatePlaylistDTO) (*Playlist, error)
	UpdatePlaylist(ctx context.Context, ownerID string, id PlaylistID, dto UpdatePlaylistDTO) (*PlaylistDetail, error)
	DeletePlaylist(ctx context.Context, ownerID string, id PlaylistID) error
	AddToPlaylist(ctx context.Context, ownerID string, id PlaylistID, dto AddTracksDTO) (*PlaylistDetail, error)
	ReorderPlaylist(ctx context.Context, ownerID string, id PlaylistID, ids []TrackID) (*PlaylistDetail, error)
	RemoveFromPlaylist(ctx context.Context, ownerID string, id PlaylistID, trackID TrackID) (*PlaylistDetail, error)
}
