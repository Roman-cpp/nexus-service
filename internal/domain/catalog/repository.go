package catalog

import "context"

// Repository интерфейс хранилища каталогов
type Repository interface {
	Create(ctx context.Context, c *Catalog) error
	GetByID(ctx context.Context, id CatalogID) (*Catalog, error)
	ListByParent(ctx context.Context, parentID *CatalogID) ([]*Catalog, error)
	HasChildren(ctx context.Context, id CatalogID) (bool, error)
	Update(ctx context.Context, c *Catalog) error
	Delete(ctx context.Context, id CatalogID) error
}
