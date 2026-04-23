package clipboard

import (
	"context"
	"nexus/pkg/pagination"
)

// Repository интерфейс хранилища буфера обмена
type Repository interface {
	Create(ctx context.Context, clipboard *Clipboard) error
	GetByID(ctx context.Context, id ClipboardID) (*Clipboard, error)
	List(ctx context.Context, params pagination.Params) (*pagination.Result[*Clipboard], error)
	Update(ctx context.Context, clipboard *Clipboard) error
	Delete(ctx context.Context, id ClipboardID) error
}
