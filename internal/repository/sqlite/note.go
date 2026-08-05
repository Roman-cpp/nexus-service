package sqlite

import (
	"context"
	"database/sql"
	"errors"

	"nexus/internal/domain/note"
	"nexus/pkg/pagination"
)

const noteColumns = `id, owner_id, title, content, created_at, updated_at`

type NoteRepo struct {
	db *sql.DB
}

func NewNoteRepo(db *sql.DB) *NoteRepo {
	return &NoteRepo{db: db}
}

func (r *NoteRepo) Create(ctx context.Context, n *note.Note) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO notes (`+noteColumns+`) VALUES (?, ?, ?, ?, ?, ?)`,
		n.ID, n.OwnerID, n.Title, n.Content, n.CreatedAt, n.UpdatedAt,
	)
	return err
}

func (r *NoteRepo) GetByID(ctx context.Context, ownerID string, id note.NoteID) (*note.Note, error) {
	n := &note.Note{}
	err := r.db.QueryRowContext(ctx,
		`SELECT `+noteColumns+` FROM notes WHERE id = ? AND owner_id = ?`, id, ownerID,
	).Scan(&n.ID, &n.OwnerID, &n.Title, &n.Content, &n.CreatedAt, &n.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, note.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	utcNote(n)
	return n, nil
}

func (r *NoteRepo) List(ctx context.Context, ownerID string, filter note.Filter, params pagination.Params) (*pagination.Result[*note.Note], error) {
	where := `WHERE owner_id = ?`
	args := []any{ownerID}
	if filter.Query != "" {
		// вхождение подстроки в заголовок или текст, регистр не важен
		where += ` AND (unicode_lower(title) LIKE unicode_lower(?) ESCAPE '\'` +
			` OR unicode_lower(content) LIKE unicode_lower(?) ESCAPE '\')`
		pattern := likePattern(filter.Query)
		args = append(args, pattern, pattern)
	}

	var total int
	if err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM notes `+where, args...).Scan(&total); err != nil {
		return nil, err
	}

	// id вторым ключом — стабильный порядок при совпадающих updated_at
	rows, err := r.db.QueryContext(ctx,
		`SELECT `+noteColumns+` FROM notes `+where+` ORDER BY updated_at DESC, id LIMIT ? OFFSET ?`,
		append(args, params.Limit, (params.Page-1)*params.Limit)...,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]*note.Note, 0, params.Limit)
	for rows.Next() {
		n := &note.Note{}
		if err := rows.Scan(&n.ID, &n.OwnerID, &n.Title, &n.Content, &n.CreatedAt, &n.UpdatedAt); err != nil {
			return nil, err
		}
		utcNote(n)
		items = append(items, n)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return &pagination.Result[*note.Note]{
		Items:      items,
		Total:      total,
		Page:       params.Page,
		Limit:      params.Limit,
		TotalPages: totalPages(total, params.Limit),
	}, nil
}

func (r *NoteRepo) Update(ctx context.Context, n *note.Note) error {
	res, err := r.db.ExecContext(ctx,
		`UPDATE notes SET title = ?, content = ?, updated_at = ? WHERE id = ? AND owner_id = ?`,
		n.Title, n.Content, n.UpdatedAt, n.ID, n.OwnerID,
	)
	if err != nil {
		return err
	}
	rows, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return note.ErrNotFound
	}
	return nil
}

func (r *NoteRepo) Delete(ctx context.Context, ownerID string, id note.NoteID) error {
	res, err := r.db.ExecContext(ctx, `DELETE FROM notes WHERE id = ? AND owner_id = ?`, id, ownerID)
	if err != nil {
		return err
	}
	rows, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return note.ErrNotFound
	}
	return nil
}

// utcNote приводит метки времени к UTC: драйвер возвращает их в зоне, с которой
// они были записаны, а наружу они уходят в ISO 8601 с зоной.
func utcNote(n *note.Note) {
	n.CreatedAt = n.CreatedAt.UTC()
	n.UpdatedAt = n.UpdatedAt.UTC()
}
