CREATE TABLE IF NOT EXISTS tasks (
    id          TEXT     PRIMARY KEY,
    owner_id    TEXT     NOT NULL,
    title       TEXT     NOT NULL CHECK (length(title) BETWEEN 1 AND 200),
    description TEXT     NOT NULL DEFAULT '' CHECK (length(description) <= 2000),
    status      TEXT     NOT NULL DEFAULT 'todo' CHECK (status IN ('todo', 'in_progress', 'done')),
    created_at  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- порядок списка задан явным ORDER BY created_at DESC, id
CREATE INDEX IF NOT EXISTS idx_tasks_owner_created_at ON tasks (owner_id, created_at DESC);
-- под фильтр по статусу и под счетчики counts
CREATE INDEX IF NOT EXISTS idx_tasks_owner_status ON tasks (owner_id, status);

CREATE TABLE IF NOT EXISTS notes (
    id         TEXT     PRIMARY KEY,
    owner_id   TEXT     NOT NULL,
    -- пустые title/content допустимы: «+ Новая» создает заметку до ввода текста,
    -- но NULL сломает поиск и рендер на фронте
    title      TEXT     NOT NULL DEFAULT '' CHECK (length(title) <= 200),
    content    TEXT     NOT NULL DEFAULT '' CHECK (length(content) <= 100000),
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_notes_owner_updated_at ON notes (owner_id, updated_at DESC);

CREATE TABLE IF NOT EXISTS calendar_notes (
    id         TEXT     PRIMARY KEY,
    owner_id   TEXT     NOT NULL,
    -- TEXT 'YYYY-MM-DD', а не DATE/DATETIME: драйвер разбирает столбцы с типом
    -- даты в time.Time и увел бы замечание на соседний день у пользователей с TZ != UTC
    date       TEXT     NOT NULL,
    text       TEXT     NOT NULL CHECK (length(text) BETWEEN 1 AND 2000),
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    -- не более одного замечания на день; автоиндекс этого UNIQUE покрывает
    -- и выборку по диапазону дат, поэтому отдельный индекс не нужен
    CONSTRAINT calendar_notes_owner_date_key UNIQUE (owner_id, date)
);
