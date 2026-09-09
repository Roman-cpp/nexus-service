package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"nexus/internal/domain/calendar"
)

const calendarNoteColumns = `id, owner_id, date, text, created_at, updated_at`

type CalendarRepo struct {
	pool *pgxpool.Pool
}

func NewCalendarRepo(pool *pgxpool.Pool) *CalendarRepo {
	return &CalendarRepo{pool: pool}
}

// ListByRange отдает замечания за диапазон включительно. Дни без замечаний
// в выборку не попадают — пустышки фронту не нужны.
func (r *CalendarRepo) ListByRange(ctx context.Context, ownerID string, rng calendar.Range) ([]*calendar.Note, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT `+calendarNoteColumns+` FROM calendar_notes
		 WHERE owner_id = $1 AND date BETWEEN $2 AND $3 ORDER BY date`,
		ownerID, rng.From, rng.To,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	notes := make([]*calendar.Note, 0)
	for rows.Next() {
		n := &calendar.Note{}
		if err := rows.Scan(&n.ID, &n.OwnerID, &n.Date, &n.Text, &n.CreatedAt, &n.UpdatedAt); err != nil {
			return nil, err
		}
		utcCalendarNote(n)
		notes = append(notes, n)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return notes, nil
}

func (r *CalendarRepo) GetByDate(ctx context.Context, ownerID string, date calendar.Date) (*calendar.Note, error) {
	n := &calendar.Note{}
	err := r.pool.QueryRow(ctx,
		`SELECT `+calendarNoteColumns+` FROM calendar_notes WHERE owner_id = $1 AND date = $2`,
		ownerID, date,
	).Scan(&n.ID, &n.OwnerID, &n.Date, &n.Text, &n.CreatedAt, &n.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, calendar.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	utcCalendarNote(n)
	return n, nil
}

// Upsert пишет замечание одним запросом: два параллельных PUT на один день
// не должны падать по UNIQUE (owner_id, date), побеждает последний записавший.
// Идентификатор и created_at существующей записи при этом сохраняются.
func (r *CalendarRepo) Upsert(ctx context.Context, n *calendar.Note) (*calendar.Note, error) {
	saved := &calendar.Note{}
	err := r.pool.QueryRow(ctx,
		`INSERT INTO calendar_notes (`+calendarNoteColumns+`) VALUES ($1, $2, $3, $4, $5, $6)
		 ON CONFLICT (owner_id, date) DO UPDATE SET text = excluded.text, updated_at = excluded.updated_at
		 RETURNING `+calendarNoteColumns,
		n.ID, n.OwnerID, n.Date, n.Text, n.CreatedAt, n.UpdatedAt,
	).Scan(&saved.ID, &saved.OwnerID, &saved.Date, &saved.Text, &saved.CreatedAt, &saved.UpdatedAt)
	if err != nil {
		return nil, err
	}

	utcCalendarNote(saved)
	return saved, nil
}

func (r *CalendarRepo) Delete(ctx context.Context, ownerID string, date calendar.Date) error {
	tag, err := r.pool.Exec(ctx,
		`DELETE FROM calendar_notes WHERE owner_id = $1 AND date = $2`, ownerID, date)
	if err != nil {
		return err
	}
	if !affectedOne(tag) {
		return calendar.ErrNotFound
	}
	return nil
}

// utcCalendarNote приводит метки времени к UTC. Поле Date конвертации не
// подлежит — это календарная дата, она читается и пишется строкой как есть.
func utcCalendarNote(n *calendar.Note) {
	n.CreatedAt = n.CreatedAt.UTC()
	n.UpdatedAt = n.UpdatedAt.UTC()
}
