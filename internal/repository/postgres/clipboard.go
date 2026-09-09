package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"nexus/internal/domain/clipboard"
	"nexus/pkg/pagination"
)

type ClipboardRepo struct {
	pool *pgxpool.Pool
}

func NewClipboardRepo(pool *pgxpool.Pool) *ClipboardRepo {
	return &ClipboardRepo{pool: pool}
}

func (r *ClipboardRepo) Create(ctx context.Context, c *clipboard.Clipboard) error {
	_, err := r.pool.Exec(ctx,
		`INSERT INTO clipboards (id, owner_id, message, created_at, updated_at) VALUES ($1, $2, $3, $4, $5)`,
		c.ID, c.OwnerID, c.Message, c.CreatedAt, c.UpdatedAt,
	)
	return err
}

func (r *ClipboardRepo) GetByID(ctx context.Context, ownerID string, id clipboard.ClipboardID) (*clipboard.Clipboard, error) {
	c := &clipboard.Clipboard{}
	err := r.pool.QueryRow(ctx,
		`SELECT id, owner_id, message, created_at, updated_at FROM clipboards WHERE id = $1 AND owner_id = $2`, id, ownerID,
	).Scan(&c.ID, &c.OwnerID, &c.Message, &c.CreatedAt, &c.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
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
	if err := r.pool.QueryRow(ctx, `SELECT COUNT(*) FROM clipboards WHERE owner_id = $1`, ownerID).Scan(&total); err != nil {
		return nil, err
	}

	rows, err := r.pool.Query(ctx,
		`SELECT id, owner_id, message, created_at, updated_at FROM clipboards WHERE owner_id = $1 ORDER BY created_at DESC LIMIT $2 OFFSET $3`,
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

	return &pagination.Result[*clipboard.Clipboard]{
		Items:      items,
		Total:      total,
		Page:       params.Page,
		Limit:      params.Limit,
		TotalPages: totalPages(total, params.Limit),
	}, nil
}

func (r *ClipboardRepo) Update(ctx context.Context, c *clipboard.Clipboard) error {
	tag, err := r.pool.Exec(ctx,
		`UPDATE clipboards SET message = $1, updated_at = $2 WHERE id = $3 AND owner_id = $4`,
		c.Message, c.UpdatedAt, c.ID, c.OwnerID,
	)
	if err != nil {
		return err
	}
	if !affectedOne(tag) {
		return clipboard.ErrNotFound
	}
	return nil
}

func (r *ClipboardRepo) Delete(ctx context.Context, ownerID string, id clipboard.ClipboardID) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM clipboards WHERE id = $1 AND owner_id = $2`, id, ownerID)
	if err != nil {
		return err
	}
	if !affectedOne(tag) {
		return clipboard.ErrNotFound
	}
	return nil
}
