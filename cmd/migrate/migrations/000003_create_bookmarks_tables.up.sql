CREATE TABLE IF NOT EXISTS bookmark_groups (
    id         TEXT     PRIMARY KEY,
    name       TEXT     NOT NULL UNIQUE,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS bookmark_tags (
    id         TEXT     PRIMARY KEY,
    name       TEXT     NOT NULL UNIQUE,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS bookmarks (
    id          TEXT     PRIMARY KEY,
    url         TEXT     NOT NULL,
    title       TEXT     NOT NULL,
    description TEXT     NOT NULL DEFAULT '',
    group_id    TEXT     REFERENCES bookmark_groups (id) ON DELETE SET NULL,
    created_at  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS bookmark_tag_links (
    bookmark_id TEXT NOT NULL REFERENCES bookmarks (id) ON DELETE CASCADE,
    tag_id      TEXT NOT NULL REFERENCES bookmark_tags (id) ON DELETE CASCADE,
    PRIMARY KEY (bookmark_id, tag_id)
);

CREATE INDEX IF NOT EXISTS idx_bookmarks_created_at ON bookmarks (created_at);
CREATE INDEX IF NOT EXISTS idx_bookmarks_group_id ON bookmarks (group_id);
CREATE INDEX IF NOT EXISTS idx_bookmark_tag_links_tag_id ON bookmark_tag_links (tag_id);
