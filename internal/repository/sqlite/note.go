package sqlite

import (
	"context"
	"database/sql"
	"errors"

	"nexus/internal/domain/note"
	"nexus/pkg/pagination"
)

const noteColumns = `id, owner_id, title, content, share_token, shared_at, created_at, updated_at`

type NoteRepo struct {
	db *sql.DB
}

func NewNoteRepo(db *sql.DB) *NoteRepo {
	return &NoteRepo{db: db}
}

func (r *NoteRepo) Create(ctx context.Context, n *note.Note) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO notes (`+noteColumns+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		n.ID, n.OwnerID, n.Title, n.Content, n.ShareToken, n.SharedAt, n.CreatedAt, n.UpdatedAt,
	)
	return err
}

func (r *NoteRepo) GetByID(ctx context.Context, ownerID string, id note.NoteID) (*note.Note, error) {
	return scanNote(r.db.QueryRowContext(ctx,
		`SELECT `+noteColumns+` FROM notes WHERE id = ? AND owner_id = ?`, id, ownerID,
	))
}

// GetByShareToken ищет заметку по публичному токену. Условия на owner_id тут
// нет намеренно: по ссылке заметку открывает кто угодно, в том числе аноним.
// Выборка покрыта частичным индексом idx_notes_share_token, а он же исключает
// строки с NULL — отозванный шаринг не найдется.
func (r *NoteRepo) GetByShareToken(ctx context.Context, token note.ShareToken) (*note.Note, error) {
	return scanNote(r.db.QueryRowContext(ctx,
		`SELECT `+noteColumns+` FROM notes WHERE share_token = ?`, token,
	))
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
		n, err := scanNote(rows)
		if err != nil {
			return nil, err
		}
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
	return affectedOne(res)
}

// UpdateShare пишет только столбцы шаринга. Отдельно от Update: тот вызывается
// автосейвом при наборе текста, и затирание share_token значением из
// устаревшего черновика молча гасило бы уже разосланную ссылку. updated_at
// тоже не трогаем — включение доступа не является правкой заметки.
func (r *NoteRepo) UpdateShare(ctx context.Context, n *note.Note) error {
	res, err := r.db.ExecContext(ctx,
		`UPDATE notes SET share_token = ?, shared_at = ? WHERE id = ? AND owner_id = ?`,
		n.ShareToken, n.SharedAt, n.ID, n.OwnerID,
	)
	if err != nil {
		return err
	}
	return affectedOne(res)
}

func (r *NoteRepo) Delete(ctx context.Context, ownerID string, id note.NoteID) error {
	res, err := r.db.ExecContext(ctx, `DELETE FROM notes WHERE id = ? AND owner_id = ?`, id, ownerID)
	if err != nil {
		return err
	}
	return affectedOne(res)
}

// noteScanner общий контракт *sql.Row и *sql.Rows — чтобы разбор строки был
// в одном месте: колонок стало восемь, и три точки чтения разъезжались бы.
type noteScanner interface {
	Scan(dest ...any) error
}

func scanNote(row noteScanner) (*note.Note, error) {
	n := &note.Note{}
	// share_token и shared_at nullable, поэтому читаются через Null-обертки:
	// сканировать NULL напрямую в *ShareToken/*time.Time драйвер не умеет
	var token sql.NullString
	var sharedAt sql.NullTime

	err := row.Scan(&n.ID, &n.OwnerID, &n.Title, &n.Content, &token, &sharedAt, &n.CreatedAt, &n.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, note.ErrNotFound
	}
	if err != nil {
		return nil, err
	}

	if token.Valid {
		t := note.ShareToken(token.String)
		n.ShareToken = &t
	}
	if sharedAt.Valid {
		t := sharedAt.Time.UTC()
		n.SharedAt = &t
	}

	utcNote(n)
	return n, nil
}

// affectedOne приводит «строка не тронута» к ErrNotFound: заметки нет либо она
// принадлежит другому пользователю — снаружи эти случаи неразличимы.
func affectedOne(res sql.Result) error {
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
