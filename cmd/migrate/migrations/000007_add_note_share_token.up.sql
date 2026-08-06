-- Публичная ссылка на заметку: share_token непустой ⇒ заметку отдает
-- публичный эндпоинт без сессии. NULL — заметка приватная.
ALTER TABLE notes ADD COLUMN share_token TEXT;
ALTER TABLE notes ADD COLUMN shared_at DATETIME;

-- UNIQUE в ALTER TABLE ADD COLUMN недоступен, поэтому уникальность — индексом.
-- Частичный: строк с токеном много меньше, чем заметок, а под выборку по
-- токену нужны только они.
CREATE UNIQUE INDEX IF NOT EXISTS idx_notes_share_token
    ON notes (share_token) WHERE share_token IS NOT NULL;
