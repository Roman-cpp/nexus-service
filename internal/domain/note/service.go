package note

import (
	"context"

	"nexus/pkg/pagination"
)

// Service интерфейс бизнес-логики заметок
type Service interface {
	Create(ctx context.Context, ownerID string, dto CreateDTO) (*Note, error)
	GetByID(ctx context.Context, ownerID string, id NoteID) (*Note, error)
	List(ctx context.Context, ownerID string, filter Filter, params pagination.Params) (*pagination.Result[*Note], error)
	Update(ctx context.Context, ownerID string, id NoteID, dto UpdateDTO) (*Note, error)
	Delete(ctx context.Context, ownerID string, id NoteID) error
	// Share включает публичный доступ и возвращает заметку с токеном.
	// Идемпотентно: у уже расшаренной заметки токен не меняется.
	Share(ctx context.Context, ownerID string, id NoteID) (*Note, error)
	// Unshare отзывает доступ. Идемпотентно, как и Delete.
	Unshare(ctx context.Context, ownerID string, id NoteID) error
	// GetPublic отдает проекцию заметки по токену — без владельца.
	// Возвращает PublicNote, а не Note: вызывающий не должен иметь
	// возможности случайно сериализовать агрегат целиком.
	GetPublic(ctx context.Context, token ShareToken) (*PublicNote, error)
}
