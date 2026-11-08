-- Проекты: описание в Markdown, темы внутри проекта и свои задачи. Задачи
-- проектов живут отдельно от раздела «Задачи» (таблица tasks), у них свои
-- поля: тема, порядок, приоритет, срок. owner_id продублирован в темах и
-- задачах, чтобы проверка владельца не требовала соединения с projects.
CREATE TABLE IF NOT EXISTS projects (
    id          TEXT      PRIMARY KEY,
    owner_id    TEXT      NOT NULL,
    name        TEXT      NOT NULL CHECK (length(name) BETWEEN 1 AND 200),
    -- Markdown: что за проект
    description TEXT      NOT NULL DEFAULT '' CHECK (length(description) <= 100000),
    status      TEXT      NOT NULL DEFAULT 'active'
                CHECK (status IN ('active', 'paused', 'done', 'archived')),
    color       TEXT      NOT NULL DEFAULT 'blue'
                CHECK (color IN ('gray', 'blue', 'green', 'yellow', 'orange', 'red', 'purple')),
    created_at  TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at  TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_projects_owner_name ON projects (owner_id, lower(name));

-- Темы — плоский список внутри проекта; position задает порядок на странице.
CREATE TABLE IF NOT EXISTS project_topics (
    id          TEXT      PRIMARY KEY,
    project_id  TEXT      NOT NULL REFERENCES projects (id) ON DELETE CASCADE,
    owner_id    TEXT      NOT NULL,
    name        TEXT      NOT NULL CHECK (length(name) BETWEEN 1 AND 100),
    position    INTEGER   NOT NULL DEFAULT 0,
    created_at  TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at  TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_project_topics_name ON project_topics (project_id, lower(name));

CREATE TABLE IF NOT EXISTS project_tasks (
    id           TEXT      PRIMARY KEY,
    project_id   TEXT      NOT NULL REFERENCES projects (id) ON DELETE CASCADE,
    owner_id     TEXT      NOT NULL,
    -- NULL — «Без темы»: туда же уходят задачи удаленной темы
    topic_id     TEXT      REFERENCES project_topics (id) ON DELETE SET NULL,
    title        TEXT      NOT NULL CHECK (length(title) BETWEEN 1 AND 200),
    description  TEXT      NOT NULL DEFAULT '' CHECK (length(description) <= 20000),
    status       TEXT      NOT NULL DEFAULT 'todo' CHECK (status IN ('todo', 'in_progress', 'done')),
    priority     TEXT      NOT NULL DEFAULT 'normal' CHECK (priority IN ('low', 'normal', 'high')),
    -- день строкой 'YYYY-MM-DD', как у мероприятий
    due_on       TEXT,
    -- порядок внутри темы
    position     INTEGER   NOT NULL DEFAULT 0,
    completed_at TIMESTAMP,
    created_at   TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at   TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_project_tasks_project ON project_tasks (project_id, topic_id, position);
CREATE INDEX IF NOT EXISTS idx_project_tasks_due ON project_tasks (owner_id, due_on) WHERE status <> 'done';
