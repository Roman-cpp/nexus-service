-- Обратно к одной вики на пользователя. Если в разных вики у одного
-- владельца есть одинаковые названия в корне, старый индекс не создастся —
-- такие страницы нужно переименовать до отката.
DROP INDEX IF EXISTS idx_wiki_pages_wiki_id;
DROP INDEX IF EXISTS uq_wiki_pages_sibling_title;
ALTER TABLE wiki_pages DROP COLUMN IF EXISTS wiki_id;
DROP TABLE IF EXISTS wikis;
CREATE UNIQUE INDEX IF NOT EXISTS uq_wiki_pages_sibling_title
    ON wiki_pages (owner_id, COALESCE(parent_id, ''), lower(title));
