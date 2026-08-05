package service

import (
	"context"
	"errors"
	"log"
	"time"

	"nexus/internal/domain/task"
	"nexus/pkg/pagination"
)

// TaskService бизнес-логика работы с задачами
type TaskService struct {
	repo task.Repository
}

// NewTaskService создает сервис задач
func NewTaskService(repo task.Repository) *TaskService {
	return &TaskService{repo: repo}
}

// Create создает задачу
func (s *TaskService) Create(ctx context.Context, ownerID string, dto task.CreateDTO) (*task.Task, error) {
	dto.Normalize()
	if err := dto.Validate(); err != nil {
		return nil, err
	}

	t := task.NewTask(ownerID, dto.Title, dto.Description, *dto.Status)
	if err := s.repo.Create(ctx, t); err != nil {
		return nil, err
	}

	logTask("created", t.OwnerID, t.ID, t.Status)
	return t, nil
}

// GetByID получает задачу по идентификатору
func (s *TaskService) GetByID(ctx context.Context, ownerID string, id task.TaskID) (*task.Task, error) {
	return s.repo.GetByID(ctx, ownerID, id)
}

// List возвращает страницу списка вместе со счетчиками по всем задачам:
// счетчики не зависят от фильтра и страницы, их показывают чипы-фильтры.
func (s *TaskService) List(ctx context.Context, ownerID string, filter task.Filter, params pagination.Params) (*task.ListResult, error) {
	page, err := s.repo.List(ctx, ownerID, filter, params)
	if err != nil {
		return nil, err
	}

	counts, err := s.repo.Counts(ctx, ownerID)
	if err != nil {
		return nil, err
	}

	return &task.ListResult{Page: page, Counts: counts}, nil
}

// Update частично обновляет задачу: переданные поля перезаписываются,
// остальные остаются как были. Конфликты не разрешаются — last-write-wins.
func (s *TaskService) Update(ctx context.Context, ownerID string, id task.TaskID, dto task.UpdateDTO) (*task.Task, error) {
	dto.Normalize()
	if err := dto.Validate(); err != nil {
		return nil, err
	}

	t, err := s.repo.GetByID(ctx, ownerID, id)
	if err != nil {
		return nil, err
	}

	if dto.Title != nil {
		t.Title = *dto.Title
	}
	if dto.Description != nil {
		t.Description = *dto.Description
	}
	if dto.Status != nil {
		// переходы свободные: done -> todo допустим, workflow-автомата нет
		t.Status = *dto.Status
	}
	// created_at не меняется никогда: он задает порядок списка
	t.UpdatedAt = time.Now().UTC()

	if err := s.repo.Update(ctx, t); err != nil {
		return nil, err
	}

	logTask("updated", t.OwnerID, t.ID, t.Status)
	return t, nil
}

// Delete удаляет задачу. Идемпотентно: отсутствующая или чужая задача — не
// ошибка, фронт удаляет оптимистично и повтор не должен показывать ошибку.
func (s *TaskService) Delete(ctx context.Context, ownerID string, id task.TaskID) error {
	err := s.repo.Delete(ctx, ownerID, id)
	if err != nil && !errors.Is(err, task.ErrNotFound) {
		return err
	}

	logTask("deleted", ownerID, id, "")
	return nil
}

// logTask пишет модифицирующие операции. Заголовок и описание в лог не идут —
// это пользовательский контент.
func logTask(action, ownerID string, id task.TaskID, status task.Status) {
	log.Printf("task %s owner_id=%s task_id=%s status=%s", action, ownerID, id, status)
}
