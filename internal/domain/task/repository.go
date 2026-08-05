package task

import (
	"context"

	"nexus/pkg/pagination"
)

// Filter фильтр списка задач. Status nil — без фильтрации.
type Filter struct {
	Status *Status
}

// Repository интерфейс хранилища задач
type Repository interface {
	Create(ctx context.Context, task *Task) error
	GetByID(ctx context.Context, ownerID string, id TaskID) (*Task, error)
	List(ctx context.Context, ownerID string, filter Filter, params pagination.Params) (*pagination.Result[*Task], error)
	Counts(ctx context.Context, ownerID string) (Counts, error)
	Update(ctx context.Context, task *Task) error
	Delete(ctx context.Context, ownerID string, id TaskID) error
}
