package note

import (
	"context"

	"nexus/pkg/pagination"
)

// Filter фильтр списка заметок.
// Query — регистронезависимое вхождение подстроки в заголовок или текст;
// пустая строка означает «без поиска».
type Filter struct {
	Query string
}

// Repository интерфейс хранилища заметок
type Repository interface {
	Create(ctx context.Context, note *Note) error
	GetByID(ctx context.Context, ownerID string, id NoteID) (*Note, error)
	List(ctx context.Context, ownerID string, filter Filter, params pagination.Params) (*pagination.Result[*Note], error)
	Update(ctx context.Context, note *Note) error
	Delete(ctx context.Context, ownerID string, id NoteID) error
}
