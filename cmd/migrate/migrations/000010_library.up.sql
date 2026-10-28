-- Библиотека: книги со ссылкой и/или PDF, полки, закладки страниц.
-- Байты PDF и обложек лежат в S3 под storage_key, здесь — только сведения о
-- них. Перечисления в CHECK совпадают с тегами oneof в domain/library.

CREATE TABLE IF NOT EXISTS library_shelves (
    id         TEXT      PRIMARY KEY,
    owner_id   TEXT      NOT NULL,
    name       TEXT      NOT NULL CHECK (length(name) BETWEEN 1 AND 100),
    color      TEXT      NOT NULL DEFAULT 'blue'
               CHECK (color IN ('gray', 'blue', 'green', 'yellow', 'orange', 'red', 'purple')),
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE UNIQUE INDEX IF NOT EXISTS uq_library_shelves_name ON library_shelves (owner_id, lower(name));

CREATE TABLE IF NOT EXISTS library_books (
    id           TEXT      PRIMARY KEY,
    owner_id     TEXT      NOT NULL,
    title        TEXT      NOT NULL CHECK (length(title) BETWEEN 1 AND 300),
    -- число и длину авторов проверяет сервис: CHECK по элементам массива
    -- без функции не выразить
    authors      TEXT[]    NOT NULL DEFAULT '{}',
    year         INTEGER   CHECK (year BETWEEN 0 AND 3000),
    description  TEXT      NOT NULL DEFAULT '' CHECK (length(description) <= 5000),
    url          TEXT      NOT NULL DEFAULT '' CHECK (length(url) <= 2000),
    status       TEXT      NOT NULL DEFAULT 'want'
                 CHECK (status IN ('want', 'reading', 'done', 'dropped')),
    rating       SMALLINT  CHECK (rating BETWEEN 1 AND 5),
    started_on   TEXT,     -- 'YYYY-MM-DD', как день у мероприятий
    finished_on  TEXT,
    note         TEXT      NOT NULL DEFAULT '' CHECK (length(note) <= 100000),
    current_page INTEGER   CHECK (current_page >= 1),
    page_count   INTEGER   CHECK (page_count >= 1),
    last_read_at TIMESTAMP,
    created_at   TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at   TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_library_books_owner ON library_books (owner_id, updated_at DESC);

CREATE TABLE IF NOT EXISTS library_files (
    id           TEXT      PRIMARY KEY,
    book_id      TEXT      NOT NULL REFERENCES library_books (id) ON DELETE CASCADE,
    owner_id     TEXT      NOT NULL,
    kind         TEXT      NOT NULL CHECK (kind IN ('pdf', 'cover')),
    content_type TEXT      NOT NULL,
    size         BIGINT    NOT NULL CHECK (size >= 0),
    storage_key  TEXT      NOT NULL,
    created_at   TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);
-- у книги не больше одного PDF и одной обложки
CREATE UNIQUE INDEX IF NOT EXISTS uq_library_files_kind ON library_files (book_id, kind);
-- квота считается по владельцу
CREATE INDEX IF NOT EXISTS idx_library_files_owner ON library_files (owner_id);

CREATE TABLE IF NOT EXISTS library_book_shelves (
    book_id  TEXT NOT NULL REFERENCES library_books (id) ON DELETE CASCADE,
    shelf_id TEXT NOT NULL REFERENCES library_shelves (id) ON DELETE CASCADE,
    PRIMARY KEY (book_id, shelf_id)
);
CREATE INDEX IF NOT EXISTS idx_library_book_shelves_shelf ON library_book_shelves (shelf_id);

CREATE TABLE IF NOT EXISTS library_page_marks (
    id         TEXT      PRIMARY KEY,
    book_id    TEXT      NOT NULL REFERENCES library_books (id) ON DELETE CASCADE,
    owner_id   TEXT      NOT NULL,
    page       INTEGER   NOT NULL CHECK (page >= 1),
    label      TEXT      NOT NULL DEFAULT '' CHECK (length(label) <= 200),
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_library_page_marks_book ON library_page_marks (book_id, page);
