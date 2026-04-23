CREATE TABLE IF NOT EXISTS clipboards (
    id         TEXT     PRIMARY KEY,
    message    TEXT     NOT NULL,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_clipboards_created_at ON clipboards (created_at);
