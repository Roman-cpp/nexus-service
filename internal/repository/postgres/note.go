package postgres

import (
	"context"
	"database/sql"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"nexus/internal/domain/note"
	"nexus/pkg/pagination"
)

const noteColumns = `id, owner_id, title, content, share_token, shared_at, created_at, updated_at`

type NoteRepo struct {
	pool *pgxpool.Pool
}

func NewNoteRepo(pool *pgxpool.Pool) *NoteRepo {
	return &NoteRepo{pool: pool}
}

func (r *NoteRepo) Create(ctx context.Context, n *note.Note) error {
	_, err := r.pool.Exec(ctx,
		`INSERT INTO notes (`+noteColumns+`) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
		n.ID, n.OwnerID, n.Title, n.Content, n.ShareToken, n.SharedAt, n.CreatedAt, n.UpdatedAt,
	)
	return err
}

func (r *NoteRepo) GetByID(ctx context.Context, ownerID string, id note.NoteID) (*note.Note, error) {
	return scanNote(r.pool.QueryRow(ctx,
		`SELECT `+noteColumns+` FROM notes WHERE id = $1 AND owner_id = $2`, id, ownerID,
	))
}

// GetByShareToken ищет заметку по публичному токену. Условия на owner_id тут
// нет намеренно: по ссылке заметку открывает кто угодно, в том числе аноним.
// Выборка покрыта частичным индексом idx_notes_share_token, а он же исключает
// строки с NULL — отозванный шаринг не найдется.
func (r *NoteRepo) GetByShareToken(ctx context.Context, token note.ShareToken) (*note.Note, error) {
	return scanNote(r.pool.QueryRow(ctx,
		`SELECT `+noteColumns+` FROM notes WHERE share_token = $1`, token,
	))
}

func (r *NoteRepo) List(ctx context.Context, ownerID string, filter note.Filter, params pagination.Params) (*pagination.Result[*note.Note], error) {
	where := `WHERE owner_id = ?`
	args := []any{ownerID}
	if filter.Query != "" {
		// вхождение подстроки в заголовок или текст, регистр не важен —
		// ILIKE в Postgres корректно работает с любым Unicode, включая кириллицу
		where += ` AND (title ILIKE ? ESCAPE '\' OR content ILIKE ? ESCAPE '\')`
		pattern := likePattern(filter.Query)
		args = append(args, pattern, pattern)
	}

	var total int
	if err := r.pool.QueryRow(ctx, rebind(`SELECT COUNT(*) FROM notes `+where), args...).Scan(&total); err != nil {
		return nil, err
	}

	// id вторым ключом — стабильный порядок при совпадающих updated_at
	rows, err := r.pool.Query(ctx,
		rebind(`SELECT `+noteColumns+` FROM notes `+where+` ORDER BY updated_at DESC, id LIMIT ? OFFSET ?`),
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
	tag, err := r.pool.Exec(ctx,
		`UPDATE notes SET title = $1, content = $2, updated_at = $3 WHERE id = $4 AND owner_id = $5`,
		n.Title, n.Content, n.UpdatedAt, n.ID, n.OwnerID,
	)
	if err != nil {
		return err
	}
	return affectedOneOrNotFound(tag)
}

// UpdateShare пишет только столбцы шаринга. Отдельно от Update: тот вызывается
// автосейвом при наборе текста, и затирание share_token значением из
// устаревшего черновика молча гасило бы уже разосланную ссылку. updated_at
// тоже не трогаем — включение доступа не является правкой заметки.
func (r *NoteRepo) UpdateShare(ctx context.Context, n *note.Note) error {
	tag, err := r.pool.Exec(ctx,
		`UPDATE notes SET share_token = $1, shared_at = $2 WHERE id = $3 AND owner_id = $4`,
		n.ShareToken, n.SharedAt, n.ID, n.OwnerID,
	)
	if err != nil {
		return err
	}
	return affectedOneOrNotFound(tag)
}

func (r *NoteRepo) Delete(ctx context.Context, ownerID string, id note.NoteID) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM notes WHERE id = $1 AND owner_id = $2`, id, ownerID)
	if err != nil {
		return err
	}
	return affectedOneOrNotFound(tag)
}

// noteScanner общий контракт pgx.Row и pgx.Rows — чтобы разбор строки был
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
	if errors.Is(err, pgx.ErrNoRows) {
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

// affectedOneOrNotFound приводит «строка не тронута» к ErrNotFound: заметки
// нет либо она принадлежит другому пользователю — снаружи эти случаи
// неразличимы.
func affectedOneOrNotFound(tag pgconn.CommandTag) error {
	if !affectedOne(tag) {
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
