DROP INDEX IF EXISTS idx_bookmark_tags_owner_id;
DROP INDEX IF EXISTS idx_bookmark_groups_owner_id;

CREATE TABLE bookmark_tags_old (
    id         TEXT     PRIMARY KEY,
    name       TEXT     NOT NULL UNIQUE,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
INSERT INTO bookmark_tags_old (id, name, created_at)
    SELECT id, name, created_at FROM bookmark_tags;
DROP TABLE bookmark_tags;
ALTER TABLE bookmark_tags_old RENAME TO bookmark_tags;

CREATE TABLE bookmark_groups_old (
    id         TEXT     PRIMARY KEY,
    name       TEXT     NOT NULL UNIQUE,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
INSERT INTO bookmark_groups_old (id, name, created_at, updated_at)
    SELECT id, name, created_at, updated_at FROM bookmark_groups;
DROP TABLE bookmark_groups;
ALTER TABLE bookmark_groups_old RENAME TO bookmark_groups;

DROP INDEX IF EXISTS idx_bookmarks_owner_id;
DROP INDEX IF EXISTS idx_catalogs_owner_id;
DROP INDEX IF EXISTS idx_file_shares_owner_id;
DROP INDEX IF EXISTS idx_clipboards_owner_id;

ALTER TABLE bookmarks DROP COLUMN owner_id;
ALTER TABLE catalogs DROP COLUMN owner_id;
ALTER TABLE file_shares DROP COLUMN owner_id;
ALTER TABLE clipboards DROP COLUMN owner_id;
