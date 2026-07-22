package sqlite

import (
	"context"
	"database/sql"
	"errors"

	"nexus/internal/domain/clipboard"
	"nexus/pkg/pagination"
)

type ClipboardRepo struct {
	db *sql.DB
}

func NewClipboardRepo(db *sql.DB) *ClipboardRepo {
	return &ClipboardRepo{db: db}
}

func (r *ClipboardRepo) Create(ctx context.Context, c *clipboard.Clipboard) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO clipboards (id, owner_id, message, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`,
		c.ID, c.OwnerID, c.Message, c.CreatedAt, c.UpdatedAt,
	)
	return err
}

func (r *ClipboardRepo) GetByID(ctx context.Context, ownerID string, id clipboard.ClipboardID) (*clipboard.Clipboard, error) {
	c := &clipboard.Clipboard{}
	err := r.db.QueryRowContext(ctx,
		`SELECT id, owner_id, message, created_at, updated_at FROM clipboards WHERE id = ? AND owner_id = ?`, id, ownerID,
	).Scan(&c.ID, &c.OwnerID, &c.Message, &c.CreatedAt, &c.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, clipboard.ErrNotFound
	}
	return c, err
}

func (r *ClipboardRepo) List(ctx context.Context, ownerID string, params pagination.Params) (*pagination.Result[*clipboard.Clipboard], error) {
	if params.Limit <= 0 {
		params.Limit = 20
	}
	if params.Page <= 0 {
		params.Page = 1
	}
	offset := (params.Page - 1) * params.Limit

	var total int
	if err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM clipboards WHERE owner_id = ?`, ownerID).Scan(&total); err != nil {
		return nil, err
	}

	rows, err := r.db.QueryContext(ctx,
		`SELECT id, owner_id, message, created_at, updated_at FROM clipboards WHERE owner_id = ? ORDER BY created_at DESC LIMIT ? OFFSET ?`,
		ownerID, params.Limit, offset,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]*clipboard.Clipboard, 0, params.Limit)
	for rows.Next() {
		c := &clipboard.Clipboard{}
		if err := rows.Scan(&c.ID, &c.OwnerID, &c.Message, &c.CreatedAt, &c.UpdatedAt); err != nil {
			return nil, err
		}
		items = append(items, c)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	totalPages := total / params.Limit
	if total%params.Limit != 0 {
		totalPages++
	}

	return &pagination.Result[*clipboard.Clipboard]{
		Items:      items,
		Total:      total,
		Page:       params.Page,
		Limit:      params.Limit,
		TotalPages: totalPages,
	}, nil
}

func (r *ClipboardRepo) Update(ctx context.Context, c *clipboard.Clipboard) error {
	res, err := r.db.ExecContext(ctx,
		`UPDATE clipboards SET message = ?, updated_at = ? WHERE id = ? AND owner_id = ?`,
		c.Message, c.UpdatedAt, c.ID, c.OwnerID,
	)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return clipboard.ErrNotFound
	}
	return nil
}

func (r *ClipboardRepo) Delete(ctx context.Context, ownerID string, id clipboard.ClipboardID) error {
	res, err := r.db.ExecContext(ctx, `DELETE FROM clipboards WHERE id = ? AND owner_id = ?`, id, ownerID)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return clipboard.ErrNotFound
	}
	return nil
}
