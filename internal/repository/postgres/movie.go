package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"nexus/internal/domain/movie"
)

const movieColumns = `id, owner_id, title, year, description, links, status, poster_key, poster_version,
	created_at, updated_at`

var movieOrder = map[movie.Sort]string{
	movie.SortUpdated: `ORDER BY updated_at DESC, id`,
	movie.SortAdded:   `ORDER BY created_at DESC, id`,
	movie.SortTitle:   `ORDER BY lower(title), id`,
	movie.SortYear:    `ORDER BY year DESC NULLS LAST, lower(title), id`,
}

type MovieRepo struct {
	pool *pgxpool.Pool
}

func NewMovieRepo(pool *pgxpool.Pool) *MovieRepo {
	return &MovieRepo{pool: pool}
}

func (r *MovieRepo) List(ctx context.Context, ownerID string, filter movie.ListFilter) ([]*movie.Movie, error) {
	where := ` WHERE owner_id = ?`
	args := []any{ownerID}
	if filter.Query != "" {
		where += ` AND (title ILIKE ? ESCAPE '\' OR description ILIKE ? ESCAPE '\')`
		pattern := likePattern(filter.Query)
		args = append(args, pattern, pattern)
	}
	if filter.Status != nil {
		where += ` AND status = ?`
		args = append(args, *filter.Status)
	}
	order, ok := movieOrder[filter.Sort]
	if !ok {
		order = movieOrder[movie.SortUpdated]
	}

	rows, err := r.pool.Query(ctx, rebind(`SELECT `+movieColumns+` FROM movies`+where+` `+order), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*movie.Movie{}
	for rows.Next() {
		m, err := scanMovie(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (r *MovieRepo) Get(ctx context.Context, ownerID string, id movie.ID) (*movie.Movie, error) {
	return scanMovie(r.pool.QueryRow(ctx,
		`SELECT `+movieColumns+` FROM movies WHERE id = $1 AND owner_id = $2`, id, ownerID))
}

func (r *MovieRepo) Create(ctx context.Context, m *movie.Movie) error {
	_, err := r.pool.Exec(ctx,
		`INSERT INTO movies (`+movieColumns+`) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)`,
		m.ID, m.OwnerID, m.Title, m.Year, m.Description, m.Links, m.Status, m.PosterKey, m.PosterVersion,
		m.CreatedAt, m.UpdatedAt)
	return err
}

func (r *MovieRepo) Update(ctx context.Context, m *movie.Movie) error {
	tag, err := r.pool.Exec(ctx,
		`UPDATE movies SET title = $1, year = $2, description = $3, links = $4, status = $5, updated_at = $6
		 WHERE id = $7 AND owner_id = $8`,
		m.Title, m.Year, m.Description, m.Links, m.Status, m.UpdatedAt, m.ID, m.OwnerID)
	if err != nil {
		return err
	}
	if !affectedOne(tag) {
		return movie.ErrNotFound
	}
	return nil
}

func (r *MovieRepo) Delete(ctx context.Context, ownerID string, id movie.ID) (*string, error) {
	var key *string
	err := r.pool.QueryRow(ctx,
		`DELETE FROM movies WHERE id = $1 AND owner_id = $2 RETURNING poster_key`, id, ownerID).Scan(&key)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, movie.ErrNotFound
	}
	return key, err
}

// SetPoster не трогает updated_at: постер — не правка карточки, и фильм
// не должен прыгать наверх списка «Недавно измененные».
func (r *MovieRepo) SetPoster(ctx context.Context, ownerID string, id movie.ID, key *string, version int64) error {
	tag, err := r.pool.Exec(ctx,
		`UPDATE movies SET poster_key = $1, poster_version = $2 WHERE id = $3 AND owner_id = $4`,
		key, version, id, ownerID)
	if err != nil {
		return err
	}
	if !affectedOne(tag) {
		return movie.ErrNotFound
	}
	return nil
}

func scanMovie(row pgx.Row) (*movie.Movie, error) {
	m := &movie.Movie{}
	err := row.Scan(&m.ID, &m.OwnerID, &m.Title, &m.Year, &m.Description, &m.Links, &m.Status,
		&m.PosterKey, &m.PosterVersion, &m.CreatedAt, &m.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, movie.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if m.Links == nil {
		m.Links = []movie.Link{}
	}
	m.CreatedAt, m.UpdatedAt = m.CreatedAt.UTC(), m.UpdatedAt.UTC()
	return m, nil
}
