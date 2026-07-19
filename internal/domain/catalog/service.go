package catalog

import "context"

// Service интерфейс бизнес-логики каталогов
type Service interface {
	Create(ctx context.Context, dto *CreateDTO) (*Catalog, error)
	GetByID(ctx context.Context, id CatalogID) (*Catalog, error)
	ListByParent(ctx context.Context, parentID *CatalogID) ([]*Catalog, error)
	Update(ctx context.Context, id CatalogID, dto *UpdateDTO) (*Catalog, error)
	Delete(ctx context.Context, id CatalogID) error
}
