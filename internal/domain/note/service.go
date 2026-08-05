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
}
