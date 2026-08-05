package sqlite

import (
	"context"
	"database/sql"
	"errors"

	"nexus/internal/domain/task"
	"nexus/pkg/pagination"
)

const taskColumns = `id, owner_id, title, description, status, created_at, updated_at`

type TaskRepo struct {
	db *sql.DB
}

func NewTaskRepo(db *sql.DB) *TaskRepo {
	return &TaskRepo{db: db}
}

func (r *TaskRepo) Create(ctx context.Context, t *task.Task) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO tasks (`+taskColumns+`) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		t.ID, t.OwnerID, t.Title, t.Description, t.Status, t.CreatedAt, t.UpdatedAt,
	)
	return err
}

func (r *TaskRepo) GetByID(ctx context.Context, ownerID string, id task.TaskID) (*task.Task, error) {
	t := &task.Task{}
	err := r.db.QueryRowContext(ctx,
		`SELECT `+taskColumns+` FROM tasks WHERE id = ? AND owner_id = ?`, id, ownerID,
	).Scan(&t.ID, &t.OwnerID, &t.Title, &t.Description, &t.Status, &t.CreatedAt, &t.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, task.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	utcTask(t)
	return t, nil
}

func (r *TaskRepo) List(ctx context.Context, ownerID string, filter task.Filter, params pagination.Params) (*pagination.Result[*task.Task], error) {
	where := `WHERE owner_id = ?`
	args := []any{ownerID}
	if filter.Status != nil {
		where += ` AND status = ?`
		args = append(args, *filter.Status)
	}

	var total int
	if err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM tasks `+where, args...).Scan(&total); err != nil {
		return nil, err
	}

	// created_at DESC, id — порядок задан явно и не зависит от updated_at:
	// иначе задача прыгала бы наверх при каждом переключении статуса
	rows, err := r.db.QueryContext(ctx,
		`SELECT `+taskColumns+` FROM tasks `+where+` ORDER BY created_at DESC, id LIMIT ? OFFSET ?`,
		append(args, params.Limit, (params.Page-1)*params.Limit)...,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]*task.Task, 0, params.Limit)
	for rows.Next() {
		t := &task.Task{}
		if err := rows.Scan(&t.ID, &t.OwnerID, &t.Title, &t.Description, &t.Status, &t.CreatedAt, &t.UpdatedAt); err != nil {
			return nil, err
		}
		utcTask(t)
		items = append(items, t)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return &pagination.Result[*task.Task]{
		Items:      items,
		Total:      total,
		Page:       params.Page,
		Limit:      params.Limit,
		TotalPages: totalPages(total, params.Limit),
	}, nil
}

// Counts считает задачи по статусам одним запросом по индексу (owner_id, status).
func (r *TaskRepo) Counts(ctx context.Context, ownerID string) (task.Counts, error) {
	var counts task.Counts

	rows, err := r.db.QueryContext(ctx,
		`SELECT status, COUNT(*) FROM tasks WHERE owner_id = ? GROUP BY status`, ownerID)
	if err != nil {
		return counts, err
	}
	defer rows.Close()

	for rows.Next() {
		var status task.Status
		var count int
		if err := rows.Scan(&status, &count); err != nil {
			return task.Counts{}, err
		}
		switch status {
		case task.StatusTodo:
			counts.Todo = count
		case task.StatusInProgress:
			counts.InProgress = count
		case task.StatusDone:
			counts.Done = count
		}
		counts.Total += count
	}
	if err := rows.Err(); err != nil {
		return task.Counts{}, err
	}

	return counts, nil
}

func (r *TaskRepo) Update(ctx context.Context, t *task.Task) error {
	res, err := r.db.ExecContext(ctx,
		`UPDATE tasks SET title = ?, description = ?, status = ?, updated_at = ? WHERE id = ? AND owner_id = ?`,
		t.Title, t.Description, t.Status, t.UpdatedAt, t.ID, t.OwnerID,
	)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return task.ErrNotFound
	}
	return nil
}

func (r *TaskRepo) Delete(ctx context.Context, ownerID string, id task.TaskID) error {
	res, err := r.db.ExecContext(ctx, `DELETE FROM tasks WHERE id = ? AND owner_id = ?`, id, ownerID)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return task.ErrNotFound
	}
	return nil
}

// utcTask приводит метки времени к UTC: драйвер возвращает их в зоне, с которой
// они были записаны, а наружу они уходят в ISO 8601 с зоной.
func utcTask(t *task.Task) {
	t.CreatedAt = t.CreatedAt.UTC()
	t.UpdatedAt = t.UpdatedAt.UTC()
}
