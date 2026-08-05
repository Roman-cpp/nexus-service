package calendar

import "context"

// Repository интерфейс хранилища замечаний.
// Замечание адресуется датой, а не id: на один день у пользователя приходится
// не больше одной записи, и это гарантирует UNIQUE (owner_id, date).
type Repository interface {
	ListByRange(ctx context.Context, ownerID string, r Range) ([]*Note, error)
	GetByDate(ctx context.Context, ownerID string, date Date) (*Note, error)
	// Upsert создает замечание или перезаписывает текст существующего и
	// возвращает сохраненную запись
	Upsert(ctx context.Context, note *Note) (*Note, error)
	Delete(ctx context.Context, ownerID string, date Date) error
}
