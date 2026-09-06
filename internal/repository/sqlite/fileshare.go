package sqlite

import (
	"context"
	"database/sql"
	"errors"

	"nexus/internal/domain/catalog"
	"nexus/internal/domain/fileshare"
	"nexus/pkg/pagination"
)

type FileShareRepo struct {
	db *sql.DB
}

func NewFileShareRepo(db *sql.DB) *FileShareRepo {
	return &FileShareRepo{db: db}
}

type scanner interface {
	Scan(dest ...any) error
}

func scanFileShare(row scanner) (*fileshare.FileShare, error) {
	f := &fileshare.FileShare{}
	var catalogID sql.NullString
	var expiresAt sql.NullTime
	var maxDownloads sql.NullInt64
	var contentUpdatedAt sql.NullTime
	err := row.Scan(
		&f.ID, &f.OwnerID, &f.FileName, &f.Size, &f.ContentType, &f.StoragePath,
		&f.Token, &catalogID, &expiresAt, &maxDownloads, &f.Downloads, &f.CreatedAt,
		&contentUpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	// Колонка nullable (см. миграцию 000008): SQLite не даёт задать
	// CURRENT_TIMESTAMP дефолтом в ALTER TABLE. Для записи, которую миграция
	// почему-то не заполнила, временем последней записи байтов остаётся
	// момент загрузки.
	f.ContentUpdatedAt = f.CreatedAt
	if contentUpdatedAt.Valid {
		f.ContentUpdatedAt = contentUpdatedAt.Time
	}
	if catalogID.Valid {
		id := catalog.CatalogID(catalogID.String)
		f.CatalogID = &id
	}
	if expiresAt.Valid {
		f.ExpiresAt = &expiresAt.Time
	}
	if maxDownloads.Valid {
		n := int(maxDownloads.Int64)
		f.MaxDownloads = &n
	}
	return f, nil
}

func (r *FileShareRepo) Save(ctx context.Context, f *fileshare.FileShare) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO file_shares (id, owner_id, file_name, size, content_type, storage_path, token, catalog_id, expires_at, max_downloads, downloads, created_at, content_updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		f.ID, f.OwnerID, f.FileName, f.Size, f.ContentType, f.StoragePath,
		f.Token, catalogIDValue(f.CatalogID), f.ExpiresAt, f.MaxDownloads, f.Downloads, f.CreatedAt,
		f.ContentUpdatedAt,
	)
	return err
}

func (r *FileShareRepo) GetByID(ctx context.Context, ownerID string, id fileshare.FileShareID) (*fileshare.FileShare, error) {
	row := r.db.QueryRowContext(ctx,
		`SELECT id, owner_id, file_name, size, content_type, storage_path, token, catalog_id, expires_at, max_downloads, downloads, created_at, content_updated_at
		 FROM file_shares WHERE id = ? AND owner_id = ?`, id, ownerID,
	)
	f, err := scanFileShare(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fileshare.ErrNotFound
	}
	return f, err
}

func (r *FileShareRepo) GetByToken(ctx context.Context, token fileshare.Token) (*fileshare.FileShare, error) {
	row := r.db.QueryRowContext(ctx,
		`SELECT id, owner_id, file_name, size, content_type, storage_path, token, catalog_id, expires_at, max_downloads, downloads, created_at, content_updated_at
		 FROM file_shares WHERE token = ?`, token,
	)
	f, err := scanFileShare(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fileshare.ErrNotFound
	}
	return f, err
}

func (r *FileShareRepo) List(ctx context.Context, ownerID string, filter fileshare.Filter, p pagination.Params) (*pagination.Result[*fileshare.FileShare], error) {
	if p.Limit <= 0 {
		p.Limit = 20
	}
	if p.Page <= 0 {
		p.Page = 1
	}
	offset := (p.Page - 1) * p.Limit

	where := " WHERE owner_id = ?"
	args := []any{ownerID}
	if filter.CatalogID != nil {
		where += " AND catalog_id = ?"
		args = append(args, *filter.CatalogID)
	} else {
		where += " AND catalog_id IS NULL"
	}

	var total int
	if err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM file_shares`+where, args...).Scan(&total); err != nil {
		return nil, err
	}

	rows, err := r.db.QueryContext(ctx,
		`SELECT id, owner_id, file_name, size, content_type, storage_path, token, catalog_id, expires_at, max_downloads, downloads, created_at, content_updated_at
		 FROM file_shares`+where+` ORDER BY created_at DESC LIMIT ? OFFSET ?`,
		append(args, p.Limit, offset)...,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]*fileshare.FileShare, 0, p.Limit)
	for rows.Next() {
		f, err := scanFileShare(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, f)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	totalPages := total / p.Limit
	if total%p.Limit != 0 {
		totalPages++
	}

	return &pagination.Result[*fileshare.FileShare]{
		Items:      items,
		Total:      total,
		Page:       p.Page,
		Limit:      p.Limit,
		TotalPages: totalPages,
	}, nil
}

// ListAllByOwner отдаёт все файлы владельца сразу, во всех каталогах и без
// пагинации — в отличие от List, который всегда смотрит ровно один уровень
// дерева каталогов.
func (r *FileShareRepo) ListAllByOwner(ctx context.Context, ownerID string) ([]*fileshare.FileShare, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT id, owner_id, file_name, size, content_type, storage_path, token, catalog_id, expires_at, max_downloads, downloads, created_at, content_updated_at
		 FROM file_shares WHERE owner_id = ? ORDER BY created_at`, ownerID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]*fileshare.FileShare, 0)
	for rows.Next() {
		f, err := scanFileShare(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, f)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return items, nil
}

// Update меняет только имя и каталог: содержимое на диске лежит под
// storage_path и при переименовании/переносе не двигается.
func (r *FileShareRepo) Update(ctx context.Context, f *fileshare.FileShare) error {
	var catalogID any
	if f.CatalogID != nil {
		catalogID = string(*f.CatalogID)
	}

	res, err := r.db.ExecContext(ctx,
		`UPDATE file_shares SET file_name = ?, catalog_id = ? WHERE id = ? AND owner_id = ?`,
		f.FileName, catalogID, f.ID, f.OwnerID,
	)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return fileshare.ErrNotFound
	}
	return nil
}

// UpdateContent меняет метаданные содержимого после его перезаписи на диске.
// Имя и каталог намеренно не в списке SET: правка содержимого не должна
// затирать переименование, случившееся в другой вкладке.
func (r *FileShareRepo) UpdateContent(ctx context.Context, f *fileshare.FileShare) error {
	res, err := r.db.ExecContext(ctx,
		`UPDATE file_shares SET size = ?, content_type = ?, content_updated_at = ?
		 WHERE id = ? AND owner_id = ?`,
		f.Size, f.ContentType, f.ContentUpdatedAt, f.ID, f.OwnerID,
	)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return fileshare.ErrNotFound
	}
	return nil
}

func (r *FileShareRepo) IncrementDownloads(ctx context.Context, id fileshare.FileShareID) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE file_shares SET downloads = downloads + 1 WHERE id = ?`, id,
	)
	return err
}

func (r *FileShareRepo) Delete(ctx context.Context, ownerID string, id fileshare.FileShareID) error {
	res, err := r.db.ExecContext(ctx, `DELETE FROM file_shares WHERE id = ? AND owner_id = ?`, id, ownerID)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return fileshare.ErrNotFound
	}
	return nil
}

func catalogIDValue(id *catalog.CatalogID) any {
	if id == nil {
		return nil
	}
	return *id
}
