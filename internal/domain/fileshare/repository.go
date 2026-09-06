package fileshare

import (
	"context"

	"nexus/internal/domain/catalog"
	"nexus/pkg/pagination"
)

// Filter параметры фильтрации списка файлов
type Filter struct {
	CatalogID *catalog.CatalogID
}

type Repository interface {
	Save(ctx context.Context, f *FileShare) error
	GetByID(ctx context.Context, ownerID string, id FileShareID) (*FileShare, error)
	GetByToken(ctx context.Context, token Token) (*FileShare, error)
	List(ctx context.Context, ownerID string, filter Filter, p pagination.Params) (*pagination.Result[*FileShare], error)
	// ListAllByOwner — все файлы владельца во всех каталогах разом, без
	// пагинации: нужно для архивации всего хранилища в один ZIP.
	ListAllByOwner(ctx context.Context, ownerID string) ([]*FileShare, error)
	// Update меняет только метаданные записи: имя и каталог
	Update(ctx context.Context, f *FileShare) error
	// UpdateContent меняет метаданные содержимого: размер, тип и отметку
	// ContentUpdatedAt. Имя и каталог не трогает — иначе одновременная
	// правка и переименование затирали бы друг друга.
	UpdateContent(ctx context.Context, f *FileShare) error
	IncrementDownloads(ctx context.Context, id FileShareID) error
	Delete(ctx context.Context, ownerID string, id FileShareID) error
}
