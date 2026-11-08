package postgres

import (
	"context"
	"database/sql"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"nexus/internal/domain/wiki"
)

const wikiPageColumns = `id, owner_id, wiki_id, parent_id, title, position, content, version, created_at, updated_at`

type WikiRepo struct {
	pool *pgxpool.Pool
}

func NewWikiRepo(pool *pgxpool.Pool) *WikiRepo {
	return &WikiRepo{pool: pool}
}

func (r *WikiRepo) ListWikis(ctx context.Context, ownerID string) ([]*wiki.Wiki, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT w.id, w.owner_id, w.name, w.description, w.created_at, w.updated_at,
		        (SELECT COUNT(*) FROM wiki_pages p WHERE p.wiki_id = w.id)
		 FROM wikis w WHERE w.owner_id = $1 ORDER BY lower(w.name), w.id`, ownerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	wikis := []*wiki.Wiki{}
	for rows.Next() {
		w, err := scanWiki(rows)
		if err != nil {
			return nil, err
		}
		wikis = append(wikis, w)
	}
	return wikis, rows.Err()
}

func (r *WikiRepo) GetWiki(ctx context.Context, ownerID string, id wiki.WikiID) (*wiki.Wiki, error) {
	return scanWiki(r.pool.QueryRow(ctx,
		`SELECT w.id, w.owner_id, w.name, w.description, w.created_at, w.updated_at,
		        (SELECT COUNT(*) FROM wiki_pages p WHERE p.wiki_id = w.id)
		 FROM wikis w WHERE w.id = $1 AND w.owner_id = $2`, id, ownerID))
}

func (r *WikiRepo) CreateWiki(ctx context.Context, w *wiki.Wiki) error {
	_, err := r.pool.Exec(ctx,
		`INSERT INTO wikis (id, owner_id, name, description, created_at, updated_at) VALUES ($1, $2, $3, $4, $5, $6)`,
		w.ID, w.OwnerID, w.Name, w.Description, w.CreatedAt, w.UpdatedAt)
	return wikiNameTaken(err)
}

func (r *WikiRepo) UpdateWiki(ctx context.Context, w *wiki.Wiki) error {
	tag, err := r.pool.Exec(ctx,
		`UPDATE wikis SET name = $1, description = $2, updated_at = $3 WHERE id = $4 AND owner_id = $5`,
		w.Name, w.Description, w.UpdatedAt, w.ID, w.OwnerID)
	if err != nil {
		return wikiNameTaken(err)
	}
	if !affectedOne(tag) {
		return wiki.ErrWikiNotFound
	}
	return nil
}

// DeleteWiki — страницы уходят каскадом по wiki_id.
func (r *WikiRepo) DeleteWiki(ctx context.Context, ownerID string, id wiki.WikiID) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM wikis WHERE id = $1 AND owner_id = $2`, id, ownerID)
	if err != nil {
		return err
	}
	if !affectedOne(tag) {
		return wiki.ErrWikiNotFound
	}
	return nil
}

// ImportWikis пишет вики и страницы пачкой в одной транзакции: тысячи
// страниц — один круг до базы на вики, а не тысяча.
func (r *WikiRepo) ImportWikis(ctx context.Context, wikis []wiki.ImportedWiki) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	for _, iw := range wikis {
		w := iw.Wiki
		if _, err := tx.Exec(ctx,
			`INSERT INTO wikis (id, owner_id, name, description, created_at, updated_at) VALUES ($1, $2, $3, $4, $5, $6)`,
			w.ID, w.OwnerID, w.Name, w.Description, w.CreatedAt, w.UpdatedAt); err != nil {
			return wikiNameTaken(err)
		}

		batch := &pgx.Batch{}
		for _, p := range iw.Pages {
			batch.Queue(`INSERT INTO wiki_pages (`+wikiPageColumns+`) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`,
				p.ID, p.OwnerID, p.WikiID, wikiParentValue(p.ParentID), p.Title, p.Position, p.Content, p.Version, p.CreatedAt, p.UpdatedAt)
		}
		if err := tx.SendBatch(ctx, batch).Close(); err != nil {
			return wikiTitleTaken(err)
		}

		if len(iw.Attachments) == 0 {
			continue
		}
		batch = &pgx.Batch{}
		for _, a := range iw.Attachments {
			batch.Queue(`INSERT INTO wiki_attachments (`+wikiAttachmentColumns+`) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
				a.ID, a.OwnerID, a.WikiID, a.Name, a.ContentType, a.Size, a.StorageKey, a.CreatedAt, a.UpdatedAt)
		}
		if err := tx.SendBatch(ctx, batch).Close(); err != nil {
			return wikiAttachmentNameTaken(err)
		}
	}
	return tx.Commit(ctx)
}

type wikiScanner interface {
	Scan(dest ...any) error
}

func scanWiki(row wikiScanner) (*wiki.Wiki, error) {
	w := &wiki.Wiki{}
	err := row.Scan(&w.ID, &w.OwnerID, &w.Name, &w.Description, &w.CreatedAt, &w.UpdatedAt, &w.PagesCount)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, wiki.ErrWikiNotFound
	}
	if err != nil {
		return nil, err
	}
	w.CreatedAt, w.UpdatedAt = w.CreatedAt.UTC(), w.UpdatedAt.UTC()
	return w, nil
}

func (r *WikiRepo) Tree(ctx context.Context, ownerID string, wikiID wiki.WikiID) ([]wiki.Node, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT id, parent_id, title, position, updated_at FROM wiki_pages WHERE owner_id = $1 AND wiki_id = $2`,
		ownerID, wikiID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	nodes := []wiki.Node{}
	for rows.Next() {
		var n wiki.Node
		var parentID sql.NullString
		if err := rows.Scan(&n.ID, &parentID, &n.Title, &n.Position, &n.UpdatedAt); err != nil {
			return nil, err
		}
		n.ParentID = wikiParent(parentID)
		n.UpdatedAt = n.UpdatedAt.UTC()
		nodes = append(nodes, n)
	}
	return nodes, rows.Err()
}

func (r *WikiRepo) GetByID(ctx context.Context, ownerID string, id wiki.PageID) (*wiki.Page, error) {
	p := &wiki.Page{}
	var parentID sql.NullString
	err := r.pool.QueryRow(ctx,
		`SELECT `+wikiPageColumns+` FROM wiki_pages WHERE id = $1 AND owner_id = $2`, id, ownerID,
	).Scan(&p.ID, &p.OwnerID, &p.WikiID, &parentID, &p.Title, &p.Position, &p.Content, &p.Version, &p.CreatedAt, &p.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, wiki.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	p.ParentID = wikiParent(parentID)
	p.CreatedAt, p.UpdatedAt = p.CreatedAt.UTC(), p.UpdatedAt.UTC()
	return p, nil
}

func (r *WikiRepo) Create(ctx context.Context, p *wiki.Page) error {
	_, err := r.pool.Exec(ctx,
		`INSERT INTO wiki_pages (`+wikiPageColumns+`) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`,
		p.ID, p.OwnerID, p.WikiID, wikiParentValue(p.ParentID), p.Title, p.Position, p.Content, p.Version, p.CreatedAt, p.UpdatedAt,
	)
	return wikiTitleTaken(err)
}

// Update сравнивает версию в самом UPDATE, а не отдельным SELECT до него:
// между проверкой и записью успела бы пройти чужая правка.
func (r *WikiRepo) Update(ctx context.Context, p *wiki.Page, expectedVersion int) error {
	tag, err := r.pool.Exec(ctx,
		`UPDATE wiki_pages SET title = $1, content = $2, version = $3, updated_at = $4
		 WHERE id = $5 AND owner_id = $6 AND version = $7`,
		p.Title, p.Content, p.Version, p.UpdatedAt, p.ID, p.OwnerID, expectedVersion,
	)
	if err != nil {
		return wikiTitleTaken(err)
	}
	if affectedOne(tag) {
		return nil
	}
	// строка не тронута: либо страницы нет, либо версия ушла вперед
	if _, err := r.GetByID(ctx, p.OwnerID, p.ID); err != nil {
		return err
	}
	return wiki.ErrVersionConflict
}

// Move меняет родителя и позиции соседей одной транзакцией: иначе между
// шагами дерево показало бы страницу на двух местах или ни на одном.
// Название сверяет уникальный индекс — перенос к соседу с тем же названием
// получает ErrTitleTaken.
func (r *WikiRepo) Move(ctx context.Context, ownerID string, id wiki.PageID, parentID *wiki.PageID, order []wiki.PageID) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	tag, err := tx.Exec(ctx,
		`UPDATE wiki_pages SET parent_id = $1 WHERE id = $2 AND owner_id = $3`,
		wikiParentValue(parentID), id, ownerID)
	if err != nil {
		return wikiTitleTaken(err)
	}
	if !affectedOne(tag) {
		return wiki.ErrNotFound
	}

	ids := make([]string, len(order))
	for i, pageID := range order {
		ids[i] = string(pageID)
	}
	// позиция — номер в массиве; WITH ORDINALITY считает с единицы
	if _, err := tx.Exec(ctx,
		`UPDATE wiki_pages p SET position = o.n - 1
		 FROM unnest($1::text[]) WITH ORDINALITY AS o(id, n)
		 WHERE p.id = o.id AND p.owner_id = $2`,
		ids, ownerID); err != nil {
		return err
	}

	return tx.Commit(ctx)
}

func (r *WikiRepo) Delete(ctx context.Context, ownerID string, id wiki.PageID) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM wiki_pages WHERE id = $1 AND owner_id = $2`, id, ownerID)
	if err != nil {
		return err
	}
	if !affectedOne(tag) {
		return wiki.ErrNotFound
	}
	return nil
}

func (r *WikiRepo) EachContent(ctx context.Context, ownerID string, wikiID wiki.WikiID, fn func(id wiki.PageID, content string) error) error {
	rows, err := r.pool.Query(ctx,
		`SELECT id, content FROM wiki_pages WHERE owner_id = $1 AND wiki_id = $2`, ownerID, wikiID)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var id wiki.PageID
		var content string
		if err := rows.Scan(&id, &content); err != nil {
			return err
		}
		if err := fn(id, content); err != nil {
			return err
		}
	}
	return rows.Err()
}

// wikiNameTaken переводит нарушение uq_wikis_owner_name в доменную ошибку.
func wikiNameTaken(err error) error {
	if isUniqueViolation(err) {
		return wiki.ErrWikiNameTaken
	}
	return err
}

// wikiTitleTaken переводит нарушение uq_wiki_pages_sibling_title в доменную
// ошибку; других уникальных индексов у таблицы нет, кроме первичного ключа,
// а id генерирует сервис.
func wikiTitleTaken(err error) error {
	if isUniqueViolation(err) {
		return wiki.ErrTitleTaken
	}
	return err
}

func wikiParent(id sql.NullString) *wiki.PageID {
	if !id.Valid {
		return nil
	}
	p := wiki.PageID(id.String)
	return &p
}

func wikiParentValue(id *wiki.PageID) any {
	if id == nil {
		return nil
	}
	return string(*id)
}
