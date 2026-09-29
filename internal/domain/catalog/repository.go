package catalog

import "context"

// Repository интерфейс хранилища каталогов
type Repository interface {
	Create(ctx context.Context, c *Catalog) error
	GetByID(ctx context.Context, ownerID string, id CatalogID) (*Catalog, error)
	ListByParent(ctx context.Context, ownerID string, parentID *CatalogID) ([]*Catalog, error)
	Update(ctx context.Context, c *Catalog) error
	// DeleteTree одной транзакцией удаляет каталог со всем поддеревом:
	// подкаталоги и записи файлов в них. Возвращает storage_path удалённых
	// файлов — сами объекты в хранилище удаляет вызывающий, база до них
	// не дотягивается.
	DeleteTree(ctx context.Context, ownerID string, id CatalogID) (storagePaths []string, err error)
}
