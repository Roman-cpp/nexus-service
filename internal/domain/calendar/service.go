package calendar

import "context"

// Service интерфейс бизнес-логики замечаний календаря
type Service interface {
	ListByRange(ctx context.Context, ownerID string, r Range) ([]*Note, error)
	GetByDate(ctx context.Context, ownerID string, date Date) (*Note, error)
	Upsert(ctx context.Context, ownerID string, date Date, dto UpsertDTO) (*Note, error)
	Delete(ctx context.Context, ownerID string, date Date) error
}
