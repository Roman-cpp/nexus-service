CREATE TABLE IF NOT EXISTS file_shares (
    id            TEXT     PRIMARY KEY,
    file_name     TEXT     NOT NULL,
    size          INTEGER  NOT NULL,
    content_type  TEXT     NOT NULL,
    storage_path  TEXT     NOT NULL,
    token         TEXT     NOT NULL UNIQUE,
    expires_at    DATETIME,
    max_downloads INTEGER,
    downloads     INTEGER  NOT NULL DEFAULT 0,
    created_at    DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_file_shares_token ON file_shares (token);
CREATE INDEX IF NOT EXISTS idx_file_shares_created_at ON file_shares (created_at);
