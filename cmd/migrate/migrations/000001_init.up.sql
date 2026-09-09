CREATE TABLE IF NOT EXISTS clipboards (
    id         TEXT      PRIMARY KEY,
    owner_id   TEXT      NOT NULL DEFAULT '',
    message    TEXT      NOT NULL,
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_clipboards_owner_id ON clipboards (owner_id);
CREATE INDEX IF NOT EXISTS idx_clipboards_created_at ON clipboards (created_at);

CREATE TABLE IF NOT EXISTS catalogs (
    id         TEXT      PRIMARY KEY,
    owner_id   TEXT      NOT NULL DEFAULT '',
    name       TEXT      NOT NULL,
    parent_id  TEXT      REFERENCES catalogs (id) ON DELETE RESTRICT,
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_catalogs_owner_id ON catalogs (owner_id);
CREATE INDEX IF NOT EXISTS idx_catalogs_parent_id ON catalogs (parent_id);

CREATE TABLE IF NOT EXISTS file_shares (
    id                 TEXT      PRIMARY KEY,
    owner_id           TEXT      NOT NULL DEFAULT '',
    file_name          TEXT      NOT NULL,
    size               INTEGER   NOT NULL,
    content_type       TEXT      NOT NULL,
    storage_path       TEXT      NOT NULL,
    token              TEXT      NOT NULL UNIQUE,
    catalog_id         TEXT      REFERENCES catalogs (id) ON DELETE SET NULL,
    expires_at         TIMESTAMP,
    max_downloads      INTEGER,
    downloads          INTEGER   NOT NULL DEFAULT 0,
    created_at         TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    -- версия содержимого файла (см. internal/repository/postgres/fileshare.go) —
    -- меняется ровно тогда, когда меняются байты, а не на любой UPDATE
    content_updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_file_shares_owner_id ON file_shares (owner_id);
CREATE INDEX IF NOT EXISTS idx_file_shares_created_at ON file_shares (created_at);
CREATE INDEX IF NOT EXISTS idx_file_shares_catalog_id ON file_shares (catalog_id);

CREATE TABLE IF NOT EXISTS bookmark_groups (
    id         TEXT      PRIMARY KEY,
    owner_id   TEXT      NOT NULL DEFAULT '',
    name       TEXT      NOT NULL,
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (owner_id, name)
);

CREATE INDEX IF NOT EXISTS idx_bookmark_groups_owner_id ON bookmark_groups (owner_id);

CREATE TABLE IF NOT EXISTS bookmark_tags (
    id         TEXT      PRIMARY KEY,
    owner_id   TEXT      NOT NULL DEFAULT '',
    name       TEXT      NOT NULL,
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (owner_id, name)
);

CREATE INDEX IF NOT EXISTS idx_bookmark_tags_owner_id ON bookmark_tags (owner_id);

CREATE TABLE IF NOT EXISTS bookmarks (
    id          TEXT      PRIMARY KEY,
    owner_id    TEXT      NOT NULL DEFAULT '',
    url         TEXT      NOT NULL,
    title       TEXT      NOT NULL,
    description TEXT      NOT NULL DEFAULT '',
    group_id    TEXT      REFERENCES bookmark_groups (id) ON DELETE SET NULL,
    created_at  TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at  TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_bookmarks_owner_id ON bookmarks (owner_id);
CREATE INDEX IF NOT EXISTS idx_bookmarks_created_at ON bookmarks (created_at);
CREATE INDEX IF NOT EXISTS idx_bookmarks_group_id ON bookmarks (group_id);

CREATE TABLE IF NOT EXISTS bookmark_tag_links (
    bookmark_id TEXT NOT NULL REFERENCES bookmarks (id) ON DELETE CASCADE,
    tag_id      TEXT NOT NULL REFERENCES bookmark_tags (id) ON DELETE CASCADE,
    PRIMARY KEY (bookmark_id, tag_id)
);

CREATE INDEX IF NOT EXISTS idx_bookmark_tag_links_tag_id ON bookmark_tag_links (tag_id);

CREATE TABLE IF NOT EXISTS tasks (
    id          TEXT      PRIMARY KEY,
    owner_id    TEXT      NOT NULL,
    title       TEXT      NOT NULL CHECK (length(title) BETWEEN 1 AND 200),
    description TEXT      NOT NULL DEFAULT '' CHECK (length(description) <= 2000),
    status      TEXT      NOT NULL DEFAULT 'todo' CHECK (status IN ('todo', 'in_progress', 'done')),
    created_at  TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at  TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- порядок списка задан явным ORDER BY created_at DESC, id
CREATE INDEX IF NOT EXISTS idx_tasks_owner_created_at ON tasks (owner_id, created_at DESC);
-- под фильтр по статусу и под счетчики counts
CREATE INDEX IF NOT EXISTS idx_tasks_owner_status ON tasks (owner_id, status);

CREATE TABLE IF NOT EXISTS notes (
    id          TEXT      PRIMARY KEY,
    owner_id    TEXT      NOT NULL,
    -- пустые title/content допустимы: «+ Новая» создает заметку до ввода текста,
    -- но NULL сломает поиск и рендер на фронте
    title       TEXT      NOT NULL DEFAULT '' CHECK (length(title) <= 200),
    content     TEXT      NOT NULL DEFAULT '' CHECK (length(content) <= 100000),
    -- непустой ⇒ заметку отдает публичный эндпоинт без сессии; NULL — приватная
    share_token TEXT,
    shared_at   TIMESTAMP,
    created_at  TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at  TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_notes_owner_updated_at ON notes (owner_id, updated_at DESC);
-- частичный: строк с токеном много меньше, чем заметок, а под выборку по
-- токену нужны только они
CREATE UNIQUE INDEX IF NOT EXISTS idx_notes_share_token
    ON notes (share_token) WHERE share_token IS NOT NULL;

CREATE TABLE IF NOT EXISTS calendar_notes (
    id         TEXT      PRIMARY KEY,
    owner_id   TEXT      NOT NULL,
    -- TEXT 'YYYY-MM-DD', а не DATE/TIMESTAMP: драйвер разбирает столбцы с типом
    -- даты в time.Time и увел бы замечание на соседний день у пользователей с TZ != UTC
    date       TEXT      NOT NULL,
    text       TEXT      NOT NULL CHECK (length(text) BETWEEN 1 AND 2000),
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    -- не более одного замечания на день; автоиндекс этого UNIQUE покрывает
    -- и выборку по диапазону дат, поэтому отдельный индекс не нужен
    CONSTRAINT calendar_notes_owner_date_key UNIQUE (owner_id, date)
);
