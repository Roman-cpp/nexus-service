-- Фильмы: карточка с описанием, постером и ссылками, где фильм можно
-- посмотреть. Байты постера лежат в S3 под poster_key.
-- Перечисления в CHECK совпадают с тегами oneof в domain/movie.

CREATE TABLE IF NOT EXISTS movies (
    id          TEXT      PRIMARY KEY,
    owner_id    TEXT      NOT NULL,
    title       TEXT      NOT NULL CHECK (length(title) BETWEEN 1 AND 300),
    year        INTEGER   CHECK (year BETWEEN 1800 AND 3000),
    description TEXT      NOT NULL DEFAULT '' CHECK (length(description) <= 20000),
    -- [{"url": "...", "label": "..."}], до 10 — предел в domain/movie
    links       JSONB     NOT NULL DEFAULT '[]',
    status      TEXT      NOT NULL DEFAULT 'want' CHECK (status IN ('want', 'watched')),
    -- poster_version 0 — постера нет; меняется с каждой загрузкой и идет
    -- клиенту в адрес картинки, чтобы кеш был неизменяемым
    poster_key     TEXT,
    poster_version BIGINT NOT NULL DEFAULT 0,
    created_at  TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at  TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_movies_owner ON movies (owner_id, updated_at DESC);
