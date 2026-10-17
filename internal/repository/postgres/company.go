package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"nexus/internal/domain/calendar"
	"nexus/internal/domain/company"
	"nexus/pkg/pagination"
)

const companyColumns = `co.id, co.owner_id, co.name, co.website, co.industry, co.description,
	co.phones, co.emails, co.messengers, co.addresses, co.tags, co.relation, co.requisites,
	co.logo_key, co.logo_version, co.created_at, co.updated_at,
	(SELECT COUNT(*) FROM contacts c WHERE c.company_id = co.id)`

// uniqueViolation — код Postgres для нарушения уникального индекса.
const uniqueViolation = "23505"

type CompanyRepo struct {
	pool *pgxpool.Pool
}

func NewCompanyRepo(pool *pgxpool.Pool) *CompanyRepo {
	return &CompanyRepo{pool: pool}
}

func companyJSON(c *company.Company) ([]any, error) {
	var out []any
	for _, v := range []any{c.Phones, c.Emails, c.Messengers, c.Addresses, c.Requisites} {
		b, err := json.Marshal(v)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, nil
}

// nameTaken переводит нарушение uq_companies_owner_name в доменную ошибку.
func nameTaken(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == uniqueViolation {
		return company.ErrNameTaken
	}
	return err
}

func (r *CompanyRepo) Create(ctx context.Context, c *company.Company) error {
	j, err := companyJSON(c)
	if err != nil {
		return err
	}
	_, err = r.pool.Exec(ctx,
		`INSERT INTO companies (id, owner_id, name, website, industry, description,
		     phones, emails, messengers, addresses, tags, relation, requisites,
		     logo_key, logo_version, created_at, updated_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17)`,
		c.ID, c.OwnerID, c.Name, c.Website, c.Industry, c.Description,
		j[0], j[1], j[2], j[3], c.Tags, c.Relation, j[4],
		c.LogoKey, c.LogoVersion, c.CreatedAt, c.UpdatedAt,
	)
	return nameTaken(err)
}

func (r *CompanyRepo) GetByID(ctx context.Context, ownerID string, id company.CompanyID) (*company.Company, error) {
	return scanCompany(r.pool.QueryRow(ctx,
		`SELECT `+companyColumns+` FROM companies co WHERE co.id = $1 AND co.owner_id = $2`, id, ownerID,
	))
}

func (r *CompanyRepo) FindByName(ctx context.Context, ownerID, name string) (*company.Company, error) {
	return scanCompany(r.pool.QueryRow(ctx,
		`SELECT `+companyColumns+` FROM companies co WHERE co.owner_id = $1 AND lower(co.name) = lower($2)`,
		ownerID, strings.TrimSpace(name),
	))
}

func (r *CompanyRepo) List(ctx context.Context, ownerID string, f company.Filter, params pagination.Params) (*pagination.Result[*company.Company], error) {
	where := `WHERE co.owner_id = ?`
	args := []any{ownerID}

	if q := strings.TrimSpace(f.Query); q != "" {
		pattern := likePattern(q)
		cond := `co.name ILIKE ? ESCAPE '\' OR co.industry ILIKE ? ESCAPE '\'
			OR co.description ILIKE ? ESCAPE '\' OR co.website ILIKE ? ESCAPE '\'
			OR co.emails::text ILIKE ? ESCAPE '\' OR array_to_string(co.tags, ' ') ILIKE ? ESCAPE '\'
			OR co.requisites->>'legal_name' ILIKE ? ESCAPE '\'`
		args = append(args, pattern, pattern, pattern, pattern, pattern, pattern, pattern)
		// ИНН и телефоны — по цифрам, как у контактов
		if digits := onlyDigits(q); len(digits) >= 3 {
			cond += ` OR co.requisites->>'inn' LIKE ? OR regexp_replace(co.phones::text, '\D', '', 'g') LIKE ?`
			args = append(args, "%"+digits+"%", "%"+digits+"%")
		}
		where += ` AND (` + cond + `)`
	}
	if f.Tag != "" {
		where += ` AND co.tags @> ARRAY[?]::text[]`
		args = append(args, f.Tag)
	}
	if f.Relation != "" {
		where += ` AND co.relation = ?`
		args = append(args, f.Relation)
	}

	var total int
	if err := r.pool.QueryRow(ctx, rebind(`SELECT COUNT(*) FROM companies co `+where), args...).Scan(&total); err != nil {
		return nil, err
	}
	rows, err := r.pool.Query(ctx,
		rebind(`SELECT `+companyColumns+` FROM companies co `+where+` ORDER BY lower(co.name), co.id LIMIT ? OFFSET ?`),
		append(args, params.Limit, (params.Page-1)*params.Limit)...,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]*company.Company, 0)
	for rows.Next() {
		c, err := scanCompany(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, c)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return &pagination.Result[*company.Company]{
		Items: items, Total: total, Page: params.Page, Limit: params.Limit,
		TotalPages: totalPages(total, params.Limit),
	}, nil
}

func (r *CompanyRepo) ListTags(ctx context.Context, ownerID string) ([]company.TagCount, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT t, COUNT(*) FROM companies, unnest(tags) AS t
		  WHERE owner_id = $1 GROUP BY t ORDER BY lower(t)`,
		ownerID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]company.TagCount, 0)
	for rows.Next() {
		var t company.TagCount
		if err := rows.Scan(&t.Name, &t.Count); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (r *CompanyRepo) Employees(ctx context.Context, ownerID string, id company.CompanyID) ([]company.Employee, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT id, first_name, last_name, position, phones, emails, photo_version
		   FROM contacts
		  WHERE owner_id = $1 AND company_id = $2
		  ORDER BY lower(btrim(first_name || ' ' || last_name)), id`,
		ownerID, id,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]company.Employee, 0)
	for rows.Next() {
		var e company.Employee
		var phones, emails []byte
		if err := rows.Scan(&e.ID, &e.FirstName, &e.LastName, &e.Position, &phones, &emails, &e.PhotoVersion); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(phones, &e.Phones); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(emails, &e.Emails); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (r *CompanyRepo) Update(ctx context.Context, c *company.Company) error {
	j, err := companyJSON(c)
	if err != nil {
		return err
	}
	tag, err := r.pool.Exec(ctx,
		`UPDATE companies SET name = $1, website = $2, industry = $3, description = $4,
		     phones = $5, emails = $6, messengers = $7, addresses = $8, tags = $9,
		     relation = $10, requisites = $11, updated_at = $12
		 WHERE id = $13 AND owner_id = $14`,
		c.Name, c.Website, c.Industry, c.Description,
		j[0], j[1], j[2], j[3], c.Tags, c.Relation, j[4], c.UpdatedAt,
		c.ID, c.OwnerID,
	)
	if err != nil {
		return nameTaken(err)
	}
	if !affectedOne(tag) {
		return company.ErrNotFound
	}
	return nil
}

func (r *CompanyRepo) Delete(ctx context.Context, ownerID string, id company.CompanyID) error {
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		// контакт держался только на компании — пусть ее название станет
		// его именем, иначе FK обнулил бы связь и нарушил contacts_name_check
		if _, err := tx.Exec(ctx,
			`UPDATE contacts c SET first_name = co.name
			   FROM companies co
			  WHERE co.id = $1 AND co.owner_id = $2 AND c.company_id = co.id
			    AND c.first_name = '' AND c.last_name = ''`,
			id, ownerID,
		); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `DELETE FROM companies WHERE id = $1 AND owner_id = $2`, id, ownerID)
		if err != nil {
			return err
		}
		if !affectedOne(tag) {
			return company.ErrNotFound
		}
		return nil
	})
}

func (r *CompanyRepo) SetLogo(ctx context.Context, ownerID string, id company.CompanyID, key *string, version int64) error {
	tag, err := r.pool.Exec(ctx,
		`UPDATE companies SET logo_key = $1, logo_version = $2 WHERE id = $3 AND owner_id = $4`,
		key, version, id, ownerID,
	)
	if err != nil {
		return err
	}
	if !affectedOne(tag) {
		return company.ErrNotFound
	}
	return nil
}

const interactionColumns = `i.id, i.company_id, i.owner_id, i.happened_on, i.kind, i.text, i.contact_id,
	COALESCE(NULLIF(btrim(c.first_name || ' ' || c.last_name), ''), ''), i.created_at`

const interactionFrom = ` FROM company_interactions i LEFT JOIN contacts c ON c.id = i.contact_id `

func (r *CompanyRepo) ListInteractions(ctx context.Context, ownerID string, id company.CompanyID, params pagination.Params) (*pagination.Result[*company.Interaction], error) {
	var total int
	if err := r.pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM company_interactions WHERE owner_id = $1 AND company_id = $2`, ownerID, id,
	).Scan(&total); err != nil {
		return nil, err
	}
	rows, err := r.pool.Query(ctx,
		`SELECT `+interactionColumns+interactionFrom+`
		  WHERE i.owner_id = $1 AND i.company_id = $2
		  ORDER BY i.happened_on DESC, i.created_at DESC
		  LIMIT $3 OFFSET $4`,
		ownerID, id, params.Limit, (params.Page-1)*params.Limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]*company.Interaction, 0)
	for rows.Next() {
		i, err := scanInteraction(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, i)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return &pagination.Result[*company.Interaction]{
		Items: items, Total: total, Page: params.Page, Limit: params.Limit,
		TotalPages: totalPages(total, params.Limit),
	}, nil
}

func (r *CompanyRepo) GetInteraction(ctx context.Context, ownerID string, id company.InteractionID) (*company.Interaction, error) {
	return scanInteraction(r.pool.QueryRow(ctx,
		`SELECT `+interactionColumns+interactionFrom+`WHERE i.id = $1 AND i.owner_id = $2`, id, ownerID,
	))
}

func (r *CompanyRepo) CreateInteraction(ctx context.Context, i *company.Interaction) error {
	_, err := r.pool.Exec(ctx,
		`INSERT INTO company_interactions (id, company_id, owner_id, happened_on, kind, text, contact_id, created_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
		i.ID, i.CompanyID, i.OwnerID, i.HappenedOn, i.Kind, i.Text, i.ContactID, i.CreatedAt,
	)
	return err
}

func (r *CompanyRepo) UpdateInteraction(ctx context.Context, i *company.Interaction) error {
	tag, err := r.pool.Exec(ctx,
		`UPDATE company_interactions SET happened_on = $1, kind = $2, text = $3, contact_id = $4
		 WHERE id = $5 AND owner_id = $6`,
		i.HappenedOn, i.Kind, i.Text, i.ContactID, i.ID, i.OwnerID,
	)
	if err != nil {
		return err
	}
	if !affectedOne(tag) {
		return company.ErrInteraction
	}
	return nil
}

func (r *CompanyRepo) DeleteInteraction(ctx context.Context, ownerID string, id company.InteractionID) error {
	_, err := r.pool.Exec(ctx, `DELETE FROM company_interactions WHERE id = $1 AND owner_id = $2`, id, ownerID)
	return err
}

func scanCompany(row scanner) (*company.Company, error) {
	c := &company.Company{}
	var phones, emails, messengers, addresses, requisites []byte
	var logoKey sql.NullString
	var relation string
	err := row.Scan(
		&c.ID, &c.OwnerID, &c.Name, &c.Website, &c.Industry, &c.Description,
		&phones, &emails, &messengers, &addresses, &c.Tags, &relation, &requisites,
		&logoKey, &c.LogoVersion, &c.CreatedAt, &c.UpdatedAt, &c.EmployeesCount,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, company.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	for _, f := range []struct {
		raw []byte
		dst any
	}{{phones, &c.Phones}, {emails, &c.Emails}, {messengers, &c.Messengers}, {addresses, &c.Addresses}, {requisites, &c.Requisites}} {
		if err := json.Unmarshal(f.raw, f.dst); err != nil {
			return nil, err
		}
	}
	c.Relation = company.Relation(relation)
	if logoKey.Valid {
		c.LogoKey = &logoKey.String
	}
	if c.Tags == nil {
		c.Tags = []string{}
	}
	c.CreatedAt, c.UpdatedAt = c.CreatedAt.UTC(), c.UpdatedAt.UTC()
	return c, nil
}

func scanInteraction(row scanner) (*company.Interaction, error) {
	i := &company.Interaction{}
	var contactID sql.NullString
	var happenedOn, kind string
	err := row.Scan(&i.ID, &i.CompanyID, &i.OwnerID, &happenedOn, &kind, &i.Text, &contactID, &i.ContactName, &i.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, company.ErrInteraction
	}
	if err != nil {
		return nil, err
	}
	i.HappenedOn = calendar.Date(happenedOn)
	i.Kind = company.InteractionKind(kind)
	if contactID.Valid {
		i.ContactID = &contactID.String
	}
	i.CreatedAt = i.CreatedAt.UTC()
	return i, nil
}
