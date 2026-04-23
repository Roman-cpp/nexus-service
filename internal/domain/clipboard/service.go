package clipboard

import (
	"context"
	"nexus/pkg/pagination"
)

// Service интерфейс бизнес-логики буфера обмена
type Service interface {
	Create(ctx context.Context, dto CreateDTO) (*Clipboard, error)
	GetByID(ctx context.Context, id ClipboardID) (*Clipboard, error)
	List(ctx context.Context, params pagination.Params) (*pagination.Result[*Clipboard], error)
	Update(ctx context.Context, id ClipboardID, dto UpdateDTO) (*Clipboard, error)
	Delete(ctx context.Context, id ClipboardID) error
}
