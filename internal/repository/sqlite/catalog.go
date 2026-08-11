package sqlite

import (
	"context"
	"database/sql"
	"errors"

	"nexus/internal/domain/catalog"
)

type CatalogRepo struct {
	db *sql.DB
}

func NewCatalogRepo(db *sql.DB) *CatalogRepo {
	return &CatalogRepo{db: db}
}

func (r *CatalogRepo) Create(ctx context.Context, c *catalog.Catalog) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO catalogs (id, owner_id, name, parent_id, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)`,
		c.ID, c.OwnerID, c.Name, parentIDValue(c.ParentID), c.CreatedAt, c.UpdatedAt,
	)
	return err
}

func (r *CatalogRepo) GetByID(ctx context.Context, ownerID string, id catalog.CatalogID) (*catalog.Catalog, error) {
	c := &catalog.Catalog{}
	var parentID sql.NullString
	err := r.db.QueryRowContext(ctx,
		`SELECT id, owner_id, name, parent_id, created_at, updated_at FROM catalogs WHERE id = ? AND owner_id = ?`, id, ownerID,
	).Scan(&c.ID, &c.OwnerID, &c.Name, &parentID, &c.CreatedAt, &c.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, catalog.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	setParentID(c, parentID)
	return c, nil
}

func (r *CatalogRepo) ListByParent(ctx context.Context, ownerID string, parentID *catalog.CatalogID) ([]*catalog.Catalog, error) {
	var rows *sql.Rows
	var err error
	if parentID == nil {
		rows, err = r.db.QueryContext(ctx,
			`SELECT id, owner_id, name, parent_id, created_at, updated_at FROM catalogs WHERE owner_id = ? AND parent_id IS NULL ORDER BY name`, ownerID,
		)
	} else {
		rows, err = r.db.QueryContext(ctx,
			`SELECT id, owner_id, name, parent_id, created_at, updated_at FROM catalogs WHERE owner_id = ? AND parent_id = ? ORDER BY name`, ownerID, *parentID,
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

func (r *CatalogRepo) HasChildren(ctx context.Context, id catalog.CatalogID) (bool, error) {
	var exists bool
	err := r.db.QueryRowContext(ctx,
		`SELECT EXISTS(SELECT 1 FROM catalogs WHERE parent_id = ?) OR EXISTS(SELECT 1 FROM file_shares WHERE catalog_id = ?)`,
		id, id,
	).Scan(&exists)
	return exists, err
}

func (r *CatalogRepo) Update(ctx context.Context, c *catalog.Catalog) error {
	res, err := r.db.ExecContext(ctx,
		`UPDATE catalogs SET name = ?, parent_id = ?, updated_at = ? WHERE id = ? AND owner_id = ?`,
		c.Name, parentIDValue(c.ParentID), c.UpdatedAt, c.ID, c.OwnerID,
	)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return catalog.ErrNotFound
	}
	return nil
}

func (r *CatalogRepo) Delete(ctx context.Context, ownerID string, id catalog.CatalogID) error {
	res, err := r.db.ExecContext(ctx, `DELETE FROM catalogs WHERE id = ? AND owner_id = ?`, id, ownerID)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return catalog.ErrNotFound
	}
	return nil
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
