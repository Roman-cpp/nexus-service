package task

import (
	"context"

	"nexus/pkg/pagination"
)

// ListResult страница списка вместе со счетчиками по всем задачам.
// Счетчики отдаются вместе со списком, а не отдельным endpoint'ом: их меняет
// любая мутация, и разделение дало бы два запроса вместо одного.
type ListResult struct {
	Page   *pagination.Result[*Task]
	Counts Counts
}

// Service интерфейс бизнес-логики задач
type Service interface {
	Create(ctx context.Context, ownerID string, dto CreateDTO) (*Task, error)
	GetByID(ctx context.Context, ownerID string, id TaskID) (*Task, error)
	List(ctx context.Context, ownerID string, filter Filter, params pagination.Params) (*ListResult, error)
	Update(ctx context.Context, ownerID string, id TaskID, dto UpdateDTO) (*Task, error)
	Delete(ctx context.Context, ownerID string, id TaskID) error
}
