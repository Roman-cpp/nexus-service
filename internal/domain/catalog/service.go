package catalog

import "context"

// Service интерфейс бизнес-логики каталогов
type Service interface {
	Create(ctx context.Context, ownerID string, dto *CreateDTO) (*Catalog, error)
	GetByID(ctx context.Context, ownerID string, id CatalogID) (*Catalog, error)
	ListByParent(ctx context.Context, ownerID string, parentID *CatalogID) ([]*Catalog, error)
	Update(ctx context.Context, ownerID string, id CatalogID, dto *UpdateDTO) (*Catalog, error)
	Delete(ctx context.Context, ownerID string, id CatalogID) error
}
