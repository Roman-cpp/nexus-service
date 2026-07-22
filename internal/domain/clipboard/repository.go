package clipboard

import (
	"context"
	"nexus/pkg/pagination"
)

// Repository интерфейс хранилища буфера обмена
type Repository interface {
	Create(ctx context.Context, clipboard *Clipboard) error
	GetByID(ctx context.Context, ownerID string, id ClipboardID) (*Clipboard, error)
	List(ctx context.Context, ownerID string, params pagination.Params) (*pagination.Result[*Clipboard], error)
	Update(ctx context.Context, clipboard *Clipboard) error
	Delete(ctx context.Context, ownerID string, id ClipboardID) error
}
