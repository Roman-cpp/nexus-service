package postgres

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"nexus/internal/domain/calendar"
	"nexus/internal/domain/catalog"
	"nexus/internal/domain/event"
	"nexus/internal/domain/fileshare"
	"nexus/pkg/pagination"
)

// eventColumns порядок колонок для scanEvent. files_count — подзапрос, а не
// колонка: прикрепления живут в event_files.
const eventColumns = `e.id, e.owner_id, e.title, e.starts_on, e.ends_on, e.start_time, e.end_time,
	e.time_zone, e.place, e.place_url, %s, e.status, e.catalog_id, e.created_at, e.updated_at,
	(SELECT COUNT(*) FROM event_files ef WHERE ef.event_id = e.id),
	COALESCE((SELECT array_agg(er.offset_minutes ORDER BY er.offset_minutes)
	          FROM event_reminders er WHERE er.event_id = e.id), '{}')`

// selectEvent — полная строка; selectEventNoNote — для списков: заметка
// бывает большой, а календарю и ленте она не нужна.
var (
	selectEvent       = `SELECT ` + strings.Replace(eventColumns, "%s", "e.note", 1) + ` FROM events e `
	selectEventNoNote = `SELECT ` + strings.Replace(eventColumns, "%s", "''", 1) + ` FROM events e `
)

type EventRepo struct {
	pool *pgxpool.Pool
}

func NewEventRepo(pool *pgxpool.Pool) *EventRepo {
	return &EventRepo{pool: pool}
}

// Create пишет мероприятие и его напоминания одной транзакцией: иначе сбой
// между ними оставил бы мероприятие без напоминаний, а повтор запроса
// завел бы второе такое же.
func (r *EventRepo) Create(ctx context.Context, e *event.Event, schedule []event.Reminder) error {
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx,
			`INSERT INTO events (id, owner_id, title, starts_on, ends_on, start_time, end_time,
			     time_zone, place, place_url, note, status, catalog_id, created_at, updated_at)
			 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15)`,
			e.ID, e.OwnerID, e.Title, e.StartsOn, e.EndsOn, e.StartTime, e.EndTime,
			e.TimeZone, e.Place, e.PlaceURL, e.Note, e.Status, catalogIDValue(e.CatalogID), e.CreatedAt, e.UpdatedAt,
		); err != nil {
			return err
		}
		return writeReminders(ctx, tx, e.ID, schedule)
	})
}

func (r *EventRepo) GetByID(ctx context.Context, ownerID string, id event.EventID) (*event.Event, error) {
	return scanEvent(r.pool.QueryRow(ctx,
		selectEvent+`WHERE e.id = $1 AND e.owner_id = $2`, id, ownerID,
	))
}

func (r *EventRepo) List(ctx context.Context, ownerID string, filter event.Filter, params pagination.Params) (*pagination.Result[*event.Event], error) {
	where := `WHERE e.owner_id = ?`
	args := []any{ownerID}
	// пересечение с диапазоном: началось не позже To, закончилось не раньше
	// From. Сравнение строк — у ISO-дат оно хронологическое.
	if filter.From != nil {
		where += ` AND e.ends_on >= ?`
		args = append(args, *filter.From)
	}
	if filter.To != nil {
		where += ` AND e.starts_on <= ?`
		args = append(args, *filter.To)
	}

	var total int
	if err := r.pool.QueryRow(ctx, rebind(`SELECT COUNT(*) FROM events e `+where), args...).Scan(&total); err != nil {
		return nil, err
	}

	// мероприятия на весь день — раньше назначенных на время того же дня;
	// id последним — стабильный порядок при совпадениях
	order := `ORDER BY e.starts_on, e.start_time NULLS FIRST, e.id`
	if filter.Desc {
		order = `ORDER BY e.starts_on DESC, e.start_time DESC NULLS LAST, e.id`
	}

	rows, err := r.pool.Query(ctx,
		rebind(selectEventNoNote+where+` `+order+` LIMIT ? OFFSET ?`),
		append(args, params.Limit, (params.Page-1)*params.Limit)...,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]*event.Event, 0, params.Limit)
	for rows.Next() {
		e, err := scanEvent(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, e)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return &pagination.Result[*event.Event]{
		Items:      items,
		Total:      total,
		Page:       params.Page,
		Limit:      params.Limit,
		TotalPages: totalPages(total, params.Limit),
	}, nil
}

// Update пишет поля мероприятия и пересобирает напоминания. catalog_id здесь
// не трогается: его ставит только SetCatalog, иначе правка формы, начатая до
// первой загрузки файла, затерла бы уже заведенный каталог.
func (r *EventRepo) Update(ctx context.Context, e *event.Event, schedule []event.Reminder) error {
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx,
			`UPDATE events SET title = $1, starts_on = $2, ends_on = $3, start_time = $4, end_time = $5,
			     time_zone = $6, place = $7, place_url = $8, note = $9, status = $10, updated_at = $11
			 WHERE id = $12 AND owner_id = $13`,
			e.Title, e.StartsOn, e.EndsOn, e.StartTime, e.EndTime,
			e.TimeZone, e.Place, e.PlaceURL, e.Note, e.Status, e.UpdatedAt,
			e.ID, e.OwnerID,
		)
		if err != nil {
			return err
		}
		if !affectedOne(tag) {
			return event.ErrNotFound
		}
		return writeReminders(ctx, tx, e.ID, schedule)
	})
}

// writeReminders приводит напоминания мероприятия к schedule. Уже ушедшее
// напоминание с прежним моментом остается отправленным — правка заметки не
// должна присылать его второй раз. Сдвинулся момент — оно снова ждет.
func writeReminders(ctx context.Context, tx pgx.Tx, id event.EventID, schedule []event.Reminder) error {
	offsets := make([]int, 0, len(schedule))
	for _, r := range schedule {
		offsets = append(offsets, r.OffsetMinutes)
	}
	if _, err := tx.Exec(ctx,
		`DELETE FROM event_reminders WHERE event_id = $1 AND NOT (offset_minutes = ANY($2))`,
		id, offsets,
	); err != nil {
		return err
	}

	for _, r := range schedule {
		if _, err := tx.Exec(ctx,
			`INSERT INTO event_reminders (event_id, offset_minutes, fire_at) VALUES ($1, $2, $3)
			 ON CONFLICT (event_id, offset_minutes) DO UPDATE
			   SET fire_at = EXCLUDED.fire_at,
			       sent_at = CASE WHEN event_reminders.fire_at = EXCLUDED.fire_at
			                      THEN event_reminders.sent_at END`,
			id, r.OffsetMinutes, r.FireAt,
		); err != nil {
			return err
		}
	}
	return nil
}

// ClaimDue забирает напоминания, которым пора сработать, и сразу отмечает их
// забранными — в одной транзакции и с SKIP LOCKED, поэтому два экземпляра
// сервиса не отправят одно напоминание дважды. Отправка идет уже после:
// лучше изредка потерять уведомление при падении посреди отправки, чем
// прислать его повторно. Отмененные мероприятия не забираются: их
// напоминания ждут, вдруг мероприятие вернут.
func (r *EventRepo) ClaimDue(ctx context.Context, now time.Time, limit int) ([]event.DueReminder, error) {
	var due []event.DueReminder
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx,
			`SELECT er.event_id, er.offset_minutes, er.fire_at,
			        e.owner_id, e.title, e.starts_on, e.start_time, e.place
			   FROM event_reminders er
			   JOIN events e ON e.id = er.event_id
			  WHERE er.sent_at IS NULL AND er.fire_at <= $1 AND e.status <> 'cancelled'
			  ORDER BY er.fire_at
			  LIMIT $2
			  FOR UPDATE OF er SKIP LOCKED`,
			now, limit,
		)
		if err != nil {
			return err
		}
		for rows.Next() {
			var d event.DueReminder
			var startTime sql.NullString
			if err := rows.Scan(&d.EventID, &d.OffsetMinutes, &d.FireAt,
				&d.OwnerID, &d.Title, &d.StartsOn, &startTime, &d.Place); err != nil {
				rows.Close()
				return err
			}
			if startTime.Valid {
				d.StartTime = &startTime.String
			}
			due = append(due, d)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}

		for _, d := range due {
			if _, err := tx.Exec(ctx,
				`UPDATE event_reminders SET sent_at = $1 WHERE event_id = $2 AND offset_minutes = $3`,
				now, d.EventID, d.OffsetMinutes,
			); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return due, nil
}

func (r *EventRepo) Delete(ctx context.Context, ownerID string, id event.EventID) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM events WHERE id = $1 AND owner_id = $2`, id, ownerID)
	if err != nil {
		return err
	}
	if !affectedOne(tag) {
		return event.ErrNotFound
	}
	return nil
}

func (r *EventRepo) SetCatalog(ctx context.Context, ownerID string, id event.EventID, catalogID catalog.CatalogID) (bool, error) {
	tag, err := r.pool.Exec(ctx,
		`UPDATE events SET catalog_id = $1 WHERE id = $2 AND owner_id = $3 AND catalog_id IS NULL`,
		catalogID, id, ownerID,
	)
	if err != nil {
		return false, err
	}
	return affectedOne(tag), nil
}

// ListFiles соединяет связи с файлами владельца: условие на f.owner_id —
// вторая линия обороны, сервис и так прикрепляет только свои файлы.
func (r *EventRepo) ListFiles(ctx context.Context, ownerID string, id event.EventID) ([]*fileshare.FileShare, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT f.id, f.owner_id, f.file_name, f.size, f.content_type, f.storage_path, f.token,
		        f.catalog_id, f.expires_at, f.max_downloads, f.downloads, f.created_at, f.content_updated_at
		   FROM event_files ef
		   JOIN file_shares f ON f.id = ef.file_id
		  WHERE ef.event_id = $1 AND f.owner_id = $2
		  ORDER BY ef.created_at, f.id`,
		id, ownerID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	files := make([]*fileshare.FileShare, 0)
	for rows.Next() {
		f, err := scanFileShare(rows)
		if err != nil {
			return nil, err
		}
		files = append(files, f)
	}
	return files, rows.Err()
}

func (r *EventRepo) AttachFile(ctx context.Context, id event.EventID, fileID fileshare.FileShareID) error {
	_, err := r.pool.Exec(ctx,
		`INSERT INTO event_files (event_id, file_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`,
		id, fileID,
	)
	return err
}

func (r *EventRepo) DetachFile(ctx context.Context, id event.EventID, fileID fileshare.FileShareID) error {
	_, err := r.pool.Exec(ctx,
		`DELETE FROM event_files WHERE event_id = $1 AND file_id = $2`, id, fileID,
	)
	return err
}

func scanEvent(row scanner) (*event.Event, error) {
	e := &event.Event{}
	// start_time, end_time и catalog_id nullable — читаются через
	// Null-обертки: сканировать NULL в *string напрямую драйвер умеет, а в
	// именованные типы вроде *CatalogID — нет, поэтому единообразно.
	var startTime, endTime, catalogID sql.NullString
	var startsOn, endsOn, status string

	err := row.Scan(
		&e.ID, &e.OwnerID, &e.Title, &startsOn, &endsOn, &startTime, &endTime,
		&e.TimeZone, &e.Place, &e.PlaceURL, &e.Note, &status, &catalogID, &e.CreatedAt, &e.UpdatedAt,
		&e.FilesCount, &e.Reminders,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, event.ErrNotFound
	}
	if err != nil {
		return nil, err
	}

	e.StartsOn, e.EndsOn = calendar.Date(startsOn), calendar.Date(endsOn)
	e.Status = event.Status(status)
	if startTime.Valid {
		e.StartTime = &startTime.String
	}
	if endTime.Valid {
		e.EndTime = &endTime.String
	}
	if catalogID.Valid {
		id := catalog.CatalogID(catalogID.String)
		e.CatalogID = &id
	}
	// метки времени наружу — в UTC, как у остальных ресурсов
	e.CreatedAt, e.UpdatedAt = e.CreatedAt.UTC(), e.UpdatedAt.UTC()
	return e, nil
}
