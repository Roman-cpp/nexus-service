package movie

import (
	"context"
	"io"
)

// Repository хранилище фильмов. Везде фильтр по владельцу: чужое — «не
// найдено», а не «запрещено».
type Repository interface {
	List(ctx context.Context, ownerID string, filter ListFilter) ([]*Movie, error)
	Get(ctx context.Context, ownerID string, id ID) (*Movie, error)
	Create(ctx context.Context, m *Movie) error
	Update(ctx context.Context, m *Movie) error
	// Delete удаляет фильм и возвращает ключ его постера (nil — не было),
	// чтобы удалить и байты.
	Delete(ctx context.Context, ownerID string, id ID) (*string, error)
	// SetPoster ставит постер; key nil и version 0 — убрать.
	SetPoster(ctx context.Context, ownerID string, id ID, key *string, version int64) error
}

// Storage байты постеров.
type Storage interface {
	Put(ctx context.Context, path string, r io.Reader) error
	Get(ctx context.Context, path string) (io.ReadSeekCloser, error)
	Delete(ctx context.Context, path string) error
}

// Service бизнес-логика фильмов.
type Service interface {
	List(ctx context.Context, ownerID string, filter ListFilter) ([]*Movie, error)
	Get(ctx context.Context, ownerID string, id ID) (*Movie, error)
	Create(ctx context.Context, ownerID string, dto CreateDTO) (*Movie, error)
	Update(ctx context.Context, ownerID string, id ID, dto UpdateDTO) (*Movie, error)
	Delete(ctx context.Context, ownerID string, id ID) error

	// SetPoster — JPEG или PNG, тип по содержимому.
	SetPoster(ctx context.Context, ownerID string, id ID, r io.Reader) (*Movie, error)
	DeletePoster(ctx context.Context, ownerID string, id ID) (*Movie, error)
	// Poster — байты постера и их тип; закрыть — забота вызывающего.
	Poster(ctx context.Context, ownerID string, id ID) (io.ReadSeekCloser, string, *Movie, error)
}
