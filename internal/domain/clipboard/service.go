package clipboard

import (
	"context"
	"nexus/pkg/pagination"
)

// Service интерфейс бизнес-логики буфера обмена
type Service interface {
	Create(ctx context.Context, ownerID string, dto CreateDTO) (*Clipboard, error)
	GetByID(ctx context.Context, ownerID string, id ClipboardID) (*Clipboard, error)
	List(ctx context.Context, ownerID string, params pagination.Params) (*pagination.Result[*Clipboard], error)
	Update(ctx context.Context, ownerID string, id ClipboardID, dto UpdateDTO) (*Clipboard, error)
	Delete(ctx context.Context, ownerID string, id ClipboardID) error
}
