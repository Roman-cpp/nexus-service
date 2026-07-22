package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	sqlite3 "github.com/mattn/go-sqlite3"

	"nexus/internal/domain/bookmark"
	"nexus/pkg/pagination"
)

type BookmarkRepo struct {
	db *sql.DB
}

func NewBookmarkRepo(db *sql.DB) *BookmarkRepo {
	return &BookmarkRepo{db: db}
}

func (r *BookmarkRepo) CreateBookmark(ctx context.Context, b *bookmark.Bookmark) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	_, err = tx.ExecContext(ctx,
		`INSERT INTO bookmarks (id, owner_id, url, title, description, group_id, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		b.ID, b.OwnerID, b.URL, b.Title, b.Description, groupIDValue(b.GroupID), b.CreatedAt, b.UpdatedAt,
	)
	if err != nil {
		return err
	}
	if err := insertTagLinks(ctx, tx, b); err != nil {
		return err
	}
	return tx.Commit()
}

func (r *BookmarkRepo) GetBookmarkByID(ctx context.Context, ownerID string, id bookmark.BookmarkID) (*bookmark.Bookmark, error) {
	b := &bookmark.Bookmark{}
	var groupID sql.NullString
	err := r.db.QueryRowContext(ctx,
		`SELECT id, owner_id, url, title, description, group_id, created_at, updated_at FROM bookmarks WHERE id = ? AND owner_id = ?`, id, ownerID,
	).Scan(&b.ID, &b.OwnerID, &b.URL, &b.Title, &b.Description, &groupID, &b.CreatedAt, &b.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, bookmark.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	setGroupID(b, groupID)

	if err := r.loadTags(ctx, []*bookmark.Bookmark{b}); err != nil {
		return nil, err
	}
	return b, nil
}

func (r *BookmarkRepo) ListBookmarks(ctx context.Context, ownerID string, filter bookmark.Filter, params pagination.Params) (*pagination.Result[*bookmark.Bookmark], error) {
	if params.Limit <= 0 {
		params.Limit = 20
	}
	if params.Page <= 0 {
		params.Page = 1
	}
	offset := (params.Page - 1) * params.Limit

	join := ""
	conds := []string{"b.owner_id = ?"}
	args := []any{ownerID}
	if filter.GroupID != "" {
		conds = append(conds, "b.group_id = ?")
		args = append(args, filter.GroupID)
	}
	if filter.Tag != "" {
		join = ` JOIN bookmark_tag_links l ON l.bookmark_id = b.id JOIN bookmark_tags t ON t.id = l.tag_id`
		conds = append(conds, "t.name = ?")
		args = append(args, filter.Tag)
	}
	where := " WHERE " + strings.Join(conds, " AND ")

	var total int
	if err := r.db.QueryRowContext(ctx,
		`SELECT COUNT(DISTINCT b.id) FROM bookmarks b`+join+where, args...,
	).Scan(&total); err != nil {
		return nil, err
	}

	rows, err := r.db.QueryContext(ctx,
		`SELECT DISTINCT b.id, b.owner_id, b.url, b.title, b.description, b.group_id, b.created_at, b.updated_at
		 FROM bookmarks b`+join+where+` ORDER BY b.created_at DESC LIMIT ? OFFSET ?`,
		append(args, params.Limit, offset)...,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]*bookmark.Bookmark, 0, params.Limit)
	for rows.Next() {
		b := &bookmark.Bookmark{}
		var groupID sql.NullString
		if err := rows.Scan(&b.ID, &b.OwnerID, &b.URL, &b.Title, &b.Description, &groupID, &b.CreatedAt, &b.UpdatedAt); err != nil {
			return nil, err
		}
		setGroupID(b, groupID)
		items = append(items, b)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	if err := r.loadTags(ctx, items); err != nil {
		return nil, err
	}

	totalPages := total / params.Limit
	if total%params.Limit != 0 {
		totalPages++
	}

	return &pagination.Result[*bookmark.Bookmark]{
		Items:      items,
		Total:      total,
		Page:       params.Page,
		Limit:      params.Limit,
		TotalPages: totalPages,
	}, nil
}

func (r *BookmarkRepo) UpdateBookmark(ctx context.Context, b *bookmark.Bookmark) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	res, err := tx.ExecContext(ctx,
		`UPDATE bookmarks SET url = ?, title = ?, description = ?, group_id = ?, updated_at = ? WHERE id = ? AND owner_id = ?`,
		b.URL, b.Title, b.Description, groupIDValue(b.GroupID), b.UpdatedAt, b.ID, b.OwnerID,
	)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return bookmark.ErrNotFound
	}

	if _, err := tx.ExecContext(ctx, `DELETE FROM bookmark_tag_links WHERE bookmark_id = ?`, b.ID); err != nil {
		return err
	}
	if err := insertTagLinks(ctx, tx, b); err != nil {
		return err
	}
	return tx.Commit()
}

func (r *BookmarkRepo) DeleteBookmark(ctx context.Context, ownerID string, id bookmark.BookmarkID) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, `DELETE FROM bookmark_tag_links WHERE bookmark_id = ?`, id); err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, `DELETE FROM bookmarks WHERE id = ? AND owner_id = ?`, id, ownerID)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return bookmark.ErrNotFound
	}
	return tx.Commit()
}

func (r *BookmarkRepo) CreateGroup(ctx context.Context, g *bookmark.Group) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO bookmark_groups (id, owner_id, name, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`,
		g.ID, g.OwnerID, g.Name, g.CreatedAt, g.UpdatedAt,
	)
	if isUniqueViolation(err) {
		return bookmark.ErrNameTaken
	}
	return err
}

func (r *BookmarkRepo) GetGroupByID(ctx context.Context, ownerID string, id bookmark.GroupID) (*bookmark.Group, error) {
	g := &bookmark.Group{}
	err := r.db.QueryRowContext(ctx,
		`SELECT id, owner_id, name, created_at, updated_at FROM bookmark_groups WHERE id = ? AND owner_id = ?`, id, ownerID,
	).Scan(&g.ID, &g.OwnerID, &g.Name, &g.CreatedAt, &g.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, bookmark.ErrGroupNotFound
	}
	return g, err
}

func (r *BookmarkRepo) ListGroups(ctx context.Context, ownerID string) ([]*bookmark.Group, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT id, owner_id, name, created_at, updated_at FROM bookmark_groups WHERE owner_id = ? ORDER BY name`, ownerID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	groups := []*bookmark.Group{}
	for rows.Next() {
		g := &bookmark.Group{}
		if err := rows.Scan(&g.ID, &g.OwnerID, &g.Name, &g.CreatedAt, &g.UpdatedAt); err != nil {
			return nil, err
		}
		groups = append(groups, g)
	}
	return groups, rows.Err()
}

func (r *BookmarkRepo) UpdateGroup(ctx context.Context, g *bookmark.Group) error {
	res, err := r.db.ExecContext(ctx,
		`UPDATE bookmark_groups SET name = ?, updated_at = ? WHERE id = ? AND owner_id = ?`,
		g.Name, g.UpdatedAt, g.ID, g.OwnerID,
	)
	if isUniqueViolation(err) {
		return bookmark.ErrNameTaken
	}
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return bookmark.ErrGroupNotFound
	}
	return nil
}

func (r *BookmarkRepo) DeleteGroup(ctx context.Context, ownerID string, id bookmark.GroupID) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, `UPDATE bookmarks SET group_id = NULL WHERE group_id = ? AND owner_id = ?`, id, ownerID); err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, `DELETE FROM bookmark_groups WHERE id = ? AND owner_id = ?`, id, ownerID)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return bookmark.ErrGroupNotFound
	}
	return tx.Commit()
}

func (r *BookmarkRepo) CreateTag(ctx context.Context, t *bookmark.Tag) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO bookmark_tags (id, owner_id, name, created_at) VALUES (?, ?, ?, ?)`,
		t.ID, t.OwnerID, t.Name, t.CreatedAt,
	)
	if isUniqueViolation(err) {
		return bookmark.ErrNameTaken
	}
	return err
}

func (r *BookmarkRepo) GetTagByName(ctx context.Context, ownerID string, name string) (*bookmark.Tag, error) {
	t := &bookmark.Tag{}
	err := r.db.QueryRowContext(ctx,
		`SELECT id, owner_id, name, created_at FROM bookmark_tags WHERE name = ? AND owner_id = ?`, name, ownerID,
	).Scan(&t.ID, &t.OwnerID, &t.Name, &t.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, bookmark.ErrTagNotFound
	}
	return t, err
}

func (r *BookmarkRepo) ListTags(ctx context.Context, ownerID string) ([]*bookmark.Tag, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT id, owner_id, name, created_at FROM bookmark_tags WHERE owner_id = ? ORDER BY name`, ownerID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	tags := []*bookmark.Tag{}
	for rows.Next() {
		t := &bookmark.Tag{}
		if err := rows.Scan(&t.ID, &t.OwnerID, &t.Name, &t.CreatedAt); err != nil {
			return nil, err
		}
		tags = append(tags, t)
	}
	return tags, rows.Err()
}

func (r *BookmarkRepo) DeleteTag(ctx context.Context, ownerID string, id bookmark.TagID) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, `DELETE FROM bookmark_tag_links WHERE tag_id = ?`, id); err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, `DELETE FROM bookmark_tags WHERE id = ? AND owner_id = ?`, id, ownerID)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return bookmark.ErrTagNotFound
	}
	return tx.Commit()
}

// loadTags загружает теги для набора закладок одним запросом
func (r *BookmarkRepo) loadTags(ctx context.Context, items []*bookmark.Bookmark) error {
	byID := make(map[bookmark.BookmarkID]*bookmark.Bookmark, len(items))
	args := make([]any, 0, len(items))
	for _, b := range items {
		b.Tags = []*bookmark.Tag{}
		byID[b.ID] = b
		args = append(args, b.ID)
	}
	if len(items) == 0 {
		return nil
	}

	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(items)), ",")
	rows, err := r.db.QueryContext(ctx, fmt.Sprintf(
		`SELECT l.bookmark_id, t.id, t.owner_id, t.name, t.created_at
		 FROM bookmark_tag_links l
		 JOIN bookmark_tags t ON t.id = l.tag_id
		 WHERE l.bookmark_id IN (%s)
		 ORDER BY t.name`, placeholders), args...,
	)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var bookmarkID bookmark.BookmarkID
		t := &bookmark.Tag{}
		if err := rows.Scan(&bookmarkID, &t.ID, &t.OwnerID, &t.Name, &t.CreatedAt); err != nil {
			return err
		}
		if b, ok := byID[bookmarkID]; ok {
			b.Tags = append(b.Tags, t)
		}
	}
	return rows.Err()
}

func insertTagLinks(ctx context.Context, tx *sql.Tx, b *bookmark.Bookmark) error {
	for _, t := range b.Tags {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO bookmark_tag_links (bookmark_id, tag_id) VALUES (?, ?)`,
			b.ID, t.ID,
		); err != nil {
			return err
		}
	}
	return nil
}

func groupIDValue(id *bookmark.GroupID) any {
	if id == nil {
		return nil
	}
	return *id
}

func setGroupID(b *bookmark.Bookmark, groupID sql.NullString) {
	if groupID.Valid {
		id := bookmark.GroupID(groupID.String)
		b.GroupID = &id
	}
}

func isUniqueViolation(err error) bool {
	var se sqlite3.Error
	if errors.As(err, &se) {
		return se.ExtendedCode == sqlite3.ErrConstraintUnique || se.ExtendedCode == sqlite3.ErrConstraintPrimaryKey
	}
	return false
}
