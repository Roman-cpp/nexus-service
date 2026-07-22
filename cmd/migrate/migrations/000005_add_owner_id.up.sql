ALTER TABLE clipboards ADD COLUMN owner_id TEXT NOT NULL DEFAULT '';
ALTER TABLE file_shares ADD COLUMN owner_id TEXT NOT NULL DEFAULT '';
ALTER TABLE catalogs ADD COLUMN owner_id TEXT NOT NULL DEFAULT '';
ALTER TABLE bookmarks ADD COLUMN owner_id TEXT NOT NULL DEFAULT '';

CREATE INDEX IF NOT EXISTS idx_clipboards_owner_id ON clipboards (owner_id);
CREATE INDEX IF NOT EXISTS idx_file_shares_owner_id ON file_shares (owner_id);
CREATE INDEX IF NOT EXISTS idx_catalogs_owner_id ON catalogs (owner_id);
CREATE INDEX IF NOT EXISTS idx_bookmarks_owner_id ON bookmarks (owner_id);

-- bookmark_groups/bookmark_tags имели глобальный UNIQUE(name); ALTER TABLE не позволяет
-- поменять constraint, поэтому таблицы пересоздаются с UNIQUE(owner_id, name)
CREATE TABLE bookmark_groups_new (
    id         TEXT     PRIMARY KEY,
    owner_id   TEXT     NOT NULL DEFAULT '',
    name       TEXT     NOT NULL,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (owner_id, name)
);
INSERT INTO bookmark_groups_new (id, name, created_at, updated_at)
    SELECT id, name, created_at, updated_at FROM bookmark_groups;
DROP TABLE bookmark_groups;
ALTER TABLE bookmark_groups_new RENAME TO bookmark_groups;

CREATE TABLE bookmark_tags_new (
    id         TEXT     PRIMARY KEY,
    owner_id   TEXT     NOT NULL DEFAULT '',
    name       TEXT     NOT NULL,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (owner_id, name)
);
INSERT INTO bookmark_tags_new (id, name, created_at)
    SELECT id, name, created_at FROM bookmark_tags;
DROP TABLE bookmark_tags;
ALTER TABLE bookmark_tags_new RENAME TO bookmark_tags;

CREATE INDEX IF NOT EXISTS idx_bookmark_groups_owner_id ON bookmark_groups (owner_id);
CREATE INDEX IF NOT EXISTS idx_bookmark_tags_owner_id ON bookmark_tags (owner_id);
