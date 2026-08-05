package sqlite

import (
	"context"
	"database/sql"
	"errors"

	"nexus/internal/domain/calendar"
)

const calendarNoteColumns = `id, owner_id, date, text, created_at, updated_at`

type CalendarRepo struct {
	db *sql.DB
}

func NewCalendarRepo(db *sql.DB) *CalendarRepo {
	return &CalendarRepo{db: db}
}

// ListByRange отдает замечания за диапазон включительно. Дни без замечаний
// в выборку не попадают — пустышки фронту не нужны.
func (r *CalendarRepo) ListByRange(ctx context.Context, ownerID string, rng calendar.Range) ([]*calendar.Note, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT `+calendarNoteColumns+` FROM calendar_notes
		 WHERE owner_id = ? AND date BETWEEN ? AND ? ORDER BY date`,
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
	err := r.db.QueryRowContext(ctx,
		`SELECT `+calendarNoteColumns+` FROM calendar_notes WHERE owner_id = ? AND date = ?`,
		ownerID, date,
	).Scan(&n.ID, &n.OwnerID, &n.Date, &n.Text, &n.CreatedAt, &n.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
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
	err := r.db.QueryRowContext(ctx,
		`INSERT INTO calendar_notes (`+calendarNoteColumns+`) VALUES (?, ?, ?, ?, ?, ?)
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
	res, err := r.db.ExecContext(ctx,
		`DELETE FROM calendar_notes WHERE owner_id = ? AND date = ?`, ownerID, date)
	if err != nil {
		return err
	}
	rows, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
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
