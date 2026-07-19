CREATE TABLE IF NOT EXISTS catalogs (
    id         TEXT     PRIMARY KEY,
    name       TEXT     NOT NULL,
    parent_id  TEXT     REFERENCES catalogs (id) ON DELETE RESTRICT,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_catalogs_parent_id ON catalogs (parent_id);

ALTER TABLE file_shares ADD COLUMN catalog_id TEXT REFERENCES catalogs (id) ON DELETE SET NULL;

CREATE INDEX IF NOT EXISTS idx_file_shares_catalog_id ON file_shares (catalog_id);
