package postgres

import (
	"context"
	"database/sql"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"nexus/internal/domain/catalog"
)

type CatalogRepo struct {
	pool *pgxpool.Pool
}

func NewCatalogRepo(pool *pgxpool.Pool) *CatalogRepo {
	return &CatalogRepo{pool: pool}
}

func (r *CatalogRepo) Create(ctx context.Context, c *catalog.Catalog) error {
	_, err := r.pool.Exec(ctx,
		`INSERT INTO catalogs (id, owner_id, name, parent_id, created_at, updated_at) VALUES ($1, $2, $3, $4, $5, $6)`,
		c.ID, c.OwnerID, c.Name, parentIDValue(c.ParentID), c.CreatedAt, c.UpdatedAt,
	)
	return err
}

func (r *CatalogRepo) GetByID(ctx context.Context, ownerID string, id catalog.CatalogID) (*catalog.Catalog, error) {
	c := &catalog.Catalog{}
	var parentID sql.NullString
	err := r.pool.QueryRow(ctx,
		`SELECT id, owner_id, name, parent_id, created_at, updated_at FROM catalogs WHERE id = $1 AND owner_id = $2`, id, ownerID,
	).Scan(&c.ID, &c.OwnerID, &c.Name, &parentID, &c.CreatedAt, &c.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, catalog.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	setParentID(c, parentID)
	return c, nil
}

func (r *CatalogRepo) ListByParent(ctx context.Context, ownerID string, parentID *catalog.CatalogID) ([]*catalog.Catalog, error) {
	var rows pgx.Rows
	var err error
	if parentID == nil {
		rows, err = r.pool.Query(ctx,
			`SELECT id, owner_id, name, parent_id, created_at, updated_at FROM catalogs WHERE owner_id = $1 AND parent_id IS NULL ORDER BY name`, ownerID,
		)
	} else {
		rows, err = r.pool.Query(ctx,
			`SELECT id, owner_id, name, parent_id, created_at, updated_at FROM catalogs WHERE owner_id = $1 AND parent_id = $2 ORDER BY name`, ownerID, *parentID,
		)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	catalogs := []*catalog.Catalog{}
	for rows.Next() {
		c := &catalog.Catalog{}
		var pID sql.NullString
		if err := rows.Scan(&c.ID, &c.OwnerID, &c.Name, &pID, &c.CreatedAt, &c.UpdatedAt); err != nil {
			return nil, err
		}
		setParentID(c, pID)
		catalogs = append(catalogs, c)
	}
	return catalogs, rows.Err()
}

func (r *CatalogRepo) Update(ctx context.Context, c *catalog.Catalog) error {
	tag, err := r.pool.Exec(ctx,
		`UPDATE catalogs SET name = $1, parent_id = $2, updated_at = $3 WHERE id = $4 AND owner_id = $5`,
		c.Name, parentIDValue(c.ParentID), c.UpdatedAt, c.ID, c.OwnerID,
	)
	if err != nil {
		return err
	}
	if !affectedOne(tag) {
		return catalog.ErrNotFound
	}
	return nil
}

// DeleteTree собирает поддерево рекурсивным запросом и удаляет его в одной
// транзакции: либо уходит всё, либо ничего.
//
// parent_id объявлен с ON DELETE RESTRICT, а RESTRICT проверяется сразу на
// каждой строке — даже если потомок удаляется тем же DELETE. Поэтому ветка
// сначала отцепляется (parent_id = NULL), а удаляется уже набором
// несвязанных строк. Записи файлов удаляются явно: у catalog_id стоит
// ON DELETE SET NULL, и без этого файлы молча переехали бы в корень.
func (r *CatalogRepo) DeleteTree(ctx context.Context, ownerID string, id catalog.CatalogID) ([]string, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	var ids []string
	err = tx.QueryRow(ctx,
		`WITH RECURSIVE tree AS (
		     SELECT id FROM catalogs WHERE id = $1 AND owner_id = $2
		     UNION
		     SELECT c.id FROM catalogs c JOIN tree t ON c.parent_id = t.id
		 )
		 SELECT coalesce(array_agg(id), '{}') FROM tree`,
		id, ownerID,
	).Scan(&ids)
	if err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return nil, catalog.ErrNotFound
	}

	rows, err := tx.Query(ctx,
		`DELETE FROM file_shares WHERE catalog_id = ANY($1) RETURNING storage_path`, ids)
	if err != nil {
		return nil, err
	}
	paths, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}

	if _, err := tx.Exec(ctx, `UPDATE catalogs SET parent_id = NULL WHERE id = ANY($1)`, ids); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM catalogs WHERE id = ANY($1)`, ids); err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return paths, nil
}

func parentIDValue(id *catalog.CatalogID) any {
	if id == nil {
		return nil
	}
	return *id
}

func setParentID(c *catalog.Catalog, parentID sql.NullString) {
	if parentID.Valid {
		id := catalog.CatalogID(parentID.String)
		c.ParentID = &id
	}
}
