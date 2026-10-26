-- Вложения вики — картинки, на которые страницы ссылаются ![[имя.png]].
-- Байты лежат в S3 под storage_key, здесь — только то, что нужно списку и
-- поиску по имени.
CREATE TABLE IF NOT EXISTS wiki_attachments (
    id           TEXT      PRIMARY KEY,
    owner_id     TEXT      NOT NULL,
    wiki_id      TEXT      NOT NULL REFERENCES wikis (id) ON DELETE CASCADE,
    -- имя с расширением: по нему Obsidian находит файл из ![[…]], и из него
    -- же получается файл в _attachments/ архива
    name         TEXT      NOT NULL CHECK (length(name) BETWEEN 1 AND 200),
    content_type TEXT      NOT NULL,
    size         BIGINT    NOT NULL CHECK (size >= 0),
    storage_key  TEXT      NOT NULL,
    created_at   TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at   TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- Имя уникально внутри вики без учета регистра: ![[Схема.png]] и
-- ![[схема.png]] в Obsidian — один и тот же файл.
CREATE UNIQUE INDEX IF NOT EXISTS uq_wiki_attachments_name ON wiki_attachments (wiki_id, lower(name));
-- квота считается по владельцу, по всем его вики
CREATE INDEX IF NOT EXISTS idx_wiki_attachments_owner ON wiki_attachments (owner_id);
