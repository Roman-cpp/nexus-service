-- Вики: дерево страниц в markdown с синтаксисом Obsidian (docs/tz-wiki.md
-- в корневом репозитории). Отдельных папок нет — у любой страницы могут
-- быть вложенные.
CREATE TABLE IF NOT EXISTS wiki_pages (
    id         TEXT      PRIMARY KEY,
    owner_id   TEXT      NOT NULL,
    -- CASCADE: удаление ветки — одна строка в DELETE. Удалить страницу с
    -- вложенными случайно не выйдет: сервис требует recursive=true
    parent_id  TEXT      REFERENCES wiki_pages (id) ON DELETE CASCADE,
    title      TEXT      NOT NULL CHECK (length(title) BETWEEN 1 AND 200),
    -- порядок среди соседей; дыры допустимы, важен только порядок
    position   INTEGER   NOT NULL DEFAULT 0,
    -- текст как есть, в синтаксисе Obsidian; предел — 1 МиБ в UTF-8
    content    TEXT      NOT NULL DEFAULT '' CHECK (octet_length(content) <= 1048576),
    -- растет при каждой правке названия или текста: сохранение со старой
    -- версией получает 409, а не затирает правку с другого устройства
    version    INTEGER   NOT NULL DEFAULT 1,
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- Название уникально среди соседей без учета регистра: из него получается
-- имя файла в архиве, а Obsidian ищет [[ссылку]] по имени без регистра.
-- COALESCE — чтобы страницы корня тоже сравнивались между собой (NULL с
-- NULL в уникальном индексе не совпадают).
CREATE UNIQUE INDEX IF NOT EXISTS uq_wiki_pages_sibling_title
    ON wiki_pages (owner_id, COALESCE(parent_id, ''), lower(title));
CREATE INDEX IF NOT EXISTS idx_wiki_pages_parent_id ON wiki_pages (parent_id);
