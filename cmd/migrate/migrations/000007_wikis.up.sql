-- Несколько вики у пользователя: у каждой своё дерево страниц, своё
-- название и свой архив — как отдельные хранилища Obsidian.
CREATE TABLE IF NOT EXISTS wikis (
    id          TEXT      PRIMARY KEY,
    owner_id    TEXT      NOT NULL,
    -- из названия получается папка в общем архиве — правила те же, что у
    -- названия страницы
    name        TEXT      NOT NULL CHECK (length(name) BETWEEN 1 AND 100),
    description TEXT      NOT NULL DEFAULT '' CHECK (length(description) <= 500),
    created_at  TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at  TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_wikis_owner_name ON wikis (owner_id, lower(name));

ALTER TABLE wiki_pages ADD COLUMN IF NOT EXISTS wiki_id TEXT REFERENCES wikis (id) ON DELETE CASCADE;

-- Страницы, заведённые до появления нескольких вики, переезжают в вики
-- «Моя вики» своего владельца.
INSERT INTO wikis (id, owner_id, name, created_at, updated_at)
SELECT gen_random_uuid()::text, owner_id, 'Моя вики', MIN(created_at), MAX(updated_at)
FROM wiki_pages
WHERE wiki_id IS NULL
GROUP BY owner_id
ON CONFLICT DO NOTHING;

UPDATE wiki_pages p SET wiki_id = w.id
FROM wikis w
WHERE p.wiki_id IS NULL AND w.owner_id = p.owner_id AND w.name = 'Моя вики';

ALTER TABLE wiki_pages ALTER COLUMN wiki_id SET NOT NULL;

-- Название уникально среди соседей внутри одной вики: в разных вики могут
-- быть свои «Заметки» в корне.
DROP INDEX IF EXISTS uq_wiki_pages_sibling_title;
CREATE UNIQUE INDEX IF NOT EXISTS uq_wiki_pages_sibling_title
    ON wiki_pages (wiki_id, COALESCE(parent_id, ''), lower(title));
CREATE INDEX IF NOT EXISTS idx_wiki_pages_wiki_id ON wiki_pages (wiki_id);
