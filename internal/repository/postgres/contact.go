package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"nexus/internal/domain/contact"
	"nexus/pkg/pagination"
)

// contactColumns — с названием компании из справочника: сам контакт его не
// хранит, только company_id. Запросы читают из contactFrom.
const contactColumns = `c.id, c.owner_id, c.first_name, c.last_name, c.company_id, COALESCE(co.name, ''), c.position,
	c.phones, c.emails, c.messengers, c.addresses, c.tags, c.note, c.favorite,
	c.birthday, c.birthday_remind_days, c.time_zone, c.birthday_next_fire_at,
	c.photo_key, c.photo_version, c.created_at, c.updated_at`

const contactFrom = ` FROM contacts c LEFT JOIN companies co ON co.id = c.company_id `

// contactSortKey — отображаемое имя для сортировки: имя и фамилия, иначе
// компания (как contact.DisplayName).
const contactSortKey = `lower(COALESCE(NULLIF(btrim(c.first_name || ' ' || c.last_name), ''), co.name, ''))`

type ContactRepo struct {
	pool *pgxpool.Pool
}

func NewContactRepo(pool *pgxpool.Pool) *ContactRepo {
	return &ContactRepo{pool: pool}
}

func (r *ContactRepo) Create(ctx context.Context, c *contact.Contact) error {
	args, err := contactArgs(c)
	if err != nil {
		return err
	}
	_, err = r.pool.Exec(ctx,
		`INSERT INTO contacts (id, owner_id, first_name, last_name, company_id, position,
		     phones, emails, messengers, addresses, tags, note, favorite,
		     birthday, birthday_remind_days, time_zone, birthday_next_fire_at,
		     photo_key, photo_version, created_at, updated_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21)`,
		args...,
	)
	return err
}

func (r *ContactRepo) GetByID(ctx context.Context, ownerID string, id contact.ContactID) (*contact.Contact, error) {
	return scanContact(r.pool.QueryRow(ctx,
		`SELECT `+contactColumns+contactFrom+`WHERE c.id = $1 AND c.owner_id = $2`, id, ownerID,
	))
}

func (r *ContactRepo) List(ctx context.Context, ownerID string, f contact.Filter, params pagination.Params) (*pagination.Result[*contact.Contact], error) {
	where := `WHERE c.owner_id = ?`
	args := []any{ownerID}

	if q := strings.TrimSpace(f.Query); q != "" {
		pattern := likePattern(q)
		cond := `c.first_name ILIKE ? ESCAPE '\' OR c.last_name ILIKE ? ESCAPE '\'
			OR (c.first_name || ' ' || c.last_name) ILIKE ? ESCAPE '\'
			OR co.name ILIKE ? ESCAPE '\' OR c.position ILIKE ? ESCAPE '\'
			OR c.emails::text ILIKE ? ESCAPE '\' OR c.messengers::text ILIKE ? ESCAPE '\'
			OR array_to_string(c.tags, ' ') ILIKE ? ESCAPE '\'`
		args = append(args, pattern, pattern, pattern, pattern, pattern, pattern, pattern, pattern)
		// номер ищем по цифрам: в базе он лежит как его записали, со
		// скобками и пробелами, а ищут обычно сплошной строкой
		if digits := onlyDigits(q); len(digits) >= 3 {
			cond += ` OR regexp_replace(c.phones::text, '\D', '', 'g') LIKE ?`
			args = append(args, "%"+digits+"%")
		}
		where += ` AND (` + cond + `)`
	}
	if f.Tag != "" {
		where += ` AND c.tags @> ARRAY[?]::text[]`
		args = append(args, f.Tag)
	}
	if f.Favorite {
		where += ` AND c.favorite`
	}

	var total int
	if err := r.pool.QueryRow(ctx, rebind(`SELECT COUNT(*)`+contactFrom+where), args...).Scan(&total); err != nil {
		return nil, err
	}

	rows, err := r.pool.Query(ctx,
		rebind(`SELECT `+contactColumns+contactFrom+where+` ORDER BY `+contactSortKey+`, c.id LIMIT ? OFFSET ?`),
		append(args, params.Limit, (params.Page-1)*params.Limit)...,
	)
	if err != nil {
		return nil, err
	}
	items, err := collectContacts(rows)
	if err != nil {
		return nil, err
	}

	return &pagination.Result[*contact.Contact]{
		Items:      items,
		Total:      total,
		Page:       params.Page,
		Limit:      params.Limit,
		TotalPages: totalPages(total, params.Limit),
	}, nil
}

func (r *ContactRepo) Update(ctx context.Context, c *contact.Contact) error {
	phones, emails, messengers, addresses, err := contactJSON(c)
	if err != nil {
		return err
	}
	tag, err := r.pool.Exec(ctx,
		`UPDATE contacts SET first_name = $1, last_name = $2, company_id = $3, position = $4,
		     phones = $5, emails = $6, messengers = $7, addresses = $8, tags = $9, note = $10,
		     favorite = $11, birthday = $12, birthday_remind_days = $13, time_zone = $14,
		     birthday_next_fire_at = $15, updated_at = $16
		 WHERE id = $17 AND owner_id = $18`,
		c.FirstName, c.LastName, c.CompanyID, c.Position,
		phones, emails, messengers, addresses, c.Tags, c.Note,
		c.Favorite, c.Birthday, c.BirthdayRemindDays, c.TimeZone,
		c.BirthdayNextFireAt, c.UpdatedAt,
		c.ID, c.OwnerID,
	)
	if err != nil {
		return err
	}
	if !affectedOne(tag) {
		return contact.ErrNotFound
	}
	return nil
}

func (r *ContactRepo) Delete(ctx context.Context, ownerID string, id contact.ContactID) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM contacts WHERE id = $1 AND owner_id = $2`, id, ownerID)
	if err != nil {
		return err
	}
	if !affectedOne(tag) {
		return contact.ErrNotFound
	}
	return nil
}

func (r *ContactRepo) SetPhoto(ctx context.Context, ownerID string, id contact.ContactID, key *string, version int64) error {
	tag, err := r.pool.Exec(ctx,
		`UPDATE contacts SET photo_key = $1, photo_version = $2 WHERE id = $3 AND owner_id = $4`,
		key, version, id, ownerID,
	)
	if err != nil {
		return err
	}
	if !affectedOne(tag) {
		return contact.ErrNotFound
	}
	return nil
}

func (r *ContactRepo) ListTags(ctx context.Context, ownerID string) ([]contact.TagCount, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT t, COUNT(*) FROM contacts, unnest(tags) AS t
		  WHERE owner_id = $1 GROUP BY t ORDER BY lower(t)`,
		ownerID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]contact.TagCount, 0)
	for rows.Next() {
		var t contact.TagCount
		if err := rows.Scan(&t.Name, &t.Count); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (r *ContactRepo) ListWithBirthdays(ctx context.Context, ownerID string) ([]*contact.Contact, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT `+contactColumns+contactFrom+`WHERE c.owner_id = $1 AND c.birthday IS NOT NULL`,
		ownerID,
	)
	if err != nil {
		return nil, err
	}
	return collectContacts(rows)
}

func (r *ContactRepo) ClaimDueBirthdays(ctx context.Context, now time.Time, limit int, advance func(*contact.Contact) *time.Time) ([]contact.DueBirthday, error) {
	var due []contact.DueBirthday
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx,
			`SELECT `+contactColumns+contactFrom+`
			  WHERE c.birthday_next_fire_at IS NOT NULL AND c.birthday_next_fire_at <= $1
			  ORDER BY c.birthday_next_fire_at
			  LIMIT $2
			  FOR UPDATE OF c SKIP LOCKED`,
			now, limit,
		)
		if err != nil {
			return err
		}
		contacts, err := collectContacts(rows)
		if err != nil {
			return err
		}

		for _, c := range contacts {
			due = append(due, contact.DueBirthday{Contact: c, FireAt: *c.BirthdayNextFireAt})
			if _, err := tx.Exec(ctx,
				`UPDATE contacts SET birthday_next_fire_at = $1 WHERE id = $2`,
				advance(c), c.ID,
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

func contactJSON(c *contact.Contact) (phones, emails, messengers, addresses []byte, err error) {
	if phones, err = json.Marshal(c.Phones); err != nil {
		return
	}
	if emails, err = json.Marshal(c.Emails); err != nil {
		return
	}
	if messengers, err = json.Marshal(c.Messengers); err != nil {
		return
	}
	addresses, err = json.Marshal(c.Addresses)
	return
}

func contactArgs(c *contact.Contact) ([]any, error) {
	phones, emails, messengers, addresses, err := contactJSON(c)
	if err != nil {
		return nil, err
	}
	return []any{
		c.ID, c.OwnerID, c.FirstName, c.LastName, c.CompanyID, c.Position,
		phones, emails, messengers, addresses, c.Tags, c.Note, c.Favorite,
		c.Birthday, c.BirthdayRemindDays, c.TimeZone, c.BirthdayNextFireAt,
		c.PhotoKey, c.PhotoVersion, c.CreatedAt, c.UpdatedAt,
	}, nil
}

func collectContacts(rows pgx.Rows) ([]*contact.Contact, error) {
	defer rows.Close()
	out := make([]*contact.Contact, 0)
	for rows.Next() {
		c, err := scanContact(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func scanContact(row scanner) (*contact.Contact, error) {
	c := &contact.Contact{}
	var phones, emails, messengers, addresses []byte
	var birthday, photoKey, companyID sql.NullString
	var remind sql.NullInt32
	var nextFire sql.NullTime

	err := row.Scan(
		&c.ID, &c.OwnerID, &c.FirstName, &c.LastName, &companyID, &c.Company, &c.Position,
		&phones, &emails, &messengers, &addresses, &c.Tags, &c.Note, &c.Favorite,
		&birthday, &remind, &c.TimeZone, &nextFire,
		&photoKey, &c.PhotoVersion, &c.CreatedAt, &c.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, contact.ErrNotFound
	}
	if err != nil {
		return nil, err
	}

	for _, f := range []struct {
		raw []byte
		dst any
	}{{phones, &c.Phones}, {emails, &c.Emails}, {messengers, &c.Messengers}, {addresses, &c.Addresses}} {
		if err := json.Unmarshal(f.raw, f.dst); err != nil {
			return nil, err
		}
	}
	if birthday.Valid {
		c.Birthday = &birthday.String
	}
	if companyID.Valid {
		c.CompanyID = &companyID.String
	}
	if remind.Valid {
		d := int(remind.Int32)
		c.BirthdayRemindDays = &d
	}
	if nextFire.Valid {
		t := nextFire.Time.UTC()
		c.BirthdayNextFireAt = &t
	}
	if photoKey.Valid {
		c.PhotoKey = &photoKey.String
	}
	if c.Tags == nil {
		c.Tags = []string{}
	}
	c.CreatedAt, c.UpdatedAt = c.CreatedAt.UTC(), c.UpdatedAt.UTC()
	return c, nil
}

func onlyDigits(s string) string {
	var b strings.Builder
	for _, r := range s {
		if unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}
