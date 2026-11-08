package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"nexus/internal/domain/wiki"
)

const wikiAttachmentColumns = `id, owner_id, wiki_id, name, content_type, size, storage_key, created_at, updated_at`

func (r *WikiRepo) ListAttachments(ctx context.Context, ownerID string, wikiID wiki.WikiID) ([]*wiki.Attachment, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT `+wikiAttachmentColumns+` FROM wiki_attachments
		 WHERE owner_id = $1 AND wiki_id = $2 ORDER BY lower(name), id`, ownerID, wikiID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []*wiki.Attachment{}
	for rows.Next() {
		a, err := scanWikiAttachment(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (r *WikiRepo) GetAttachment(ctx context.Context, ownerID string, wikiID wiki.WikiID, id wiki.AttachmentID) (*wiki.Attachment, error) {
	return scanWikiAttachment(r.pool.QueryRow(ctx,
		`SELECT `+wikiAttachmentColumns+` FROM wiki_attachments
		 WHERE id = $1 AND owner_id = $2 AND wiki_id = $3`, id, ownerID, wikiID))
}

func (r *WikiRepo) CreateAttachment(ctx context.Context, a *wiki.Attachment) error {
	_, err := r.pool.Exec(ctx,
		`INSERT INTO wiki_attachments (`+wikiAttachmentColumns+`) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
		a.ID, a.OwnerID, a.WikiID, a.Name, a.ContentType, a.Size, a.StorageKey, a.CreatedAt, a.UpdatedAt)
	return wikiAttachmentNameTaken(err)
}

func (r *WikiRepo) RenameAttachment(ctx context.Context, a *wiki.Attachment) error {
	tag, err := r.pool.Exec(ctx,
		`UPDATE wiki_attachments SET name = $1, updated_at = $2 WHERE id = $3 AND owner_id = $4 AND wiki_id = $5`,
		a.Name, a.UpdatedAt, a.ID, a.OwnerID, a.WikiID)
	if err != nil {
		return wikiAttachmentNameTaken(err)
	}
	if !affectedOne(tag) {
		return wiki.ErrAttachmentNotFound
	}
	return nil
}

func (r *WikiRepo) DeleteAttachment(ctx context.Context, ownerID string, wikiID wiki.WikiID, id wiki.AttachmentID) error {
	tag, err := r.pool.Exec(ctx,
		`DELETE FROM wiki_attachments WHERE id = $1 AND owner_id = $2 AND wiki_id = $3`, id, ownerID, wikiID)
	if err != nil {
		return err
	}
	if !affectedOne(tag) {
		return wiki.ErrAttachmentNotFound
	}
	return nil
}

func (r *WikiRepo) AttachmentsSize(ctx context.Context, ownerID string) (int64, error) {
	var size int64
	err := r.pool.QueryRow(ctx,
		`SELECT COALESCE(SUM(size), 0) FROM wiki_attachments WHERE owner_id = $1`, ownerID).Scan(&size)
	return size, err
}

func scanWikiAttachment(row wikiScanner) (*wiki.Attachment, error) {
	a := &wiki.Attachment{}
	err := row.Scan(&a.ID, &a.OwnerID, &a.WikiID, &a.Name, &a.ContentType, &a.Size, &a.StorageKey, &a.CreatedAt, &a.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, wiki.ErrAttachmentNotFound
	}
	if err != nil {
		return nil, err
	}
	a.CreatedAt, a.UpdatedAt = a.CreatedAt.UTC(), a.UpdatedAt.UTC()
	return a, nil
}

// wikiAttachmentNameTaken переводит нарушение uq_wiki_attachments_name в
// доменную ошибку.
func wikiAttachmentNameTaken(err error) error {
	if isUniqueViolation(err) {
		return wiki.ErrAttachmentNameTaken
	}
	return err
}
