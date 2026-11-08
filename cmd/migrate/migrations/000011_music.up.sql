-- Музыка: треки с загруженным аудио и/или ссылками на сервисы, слова
-- (текст или LRC), плейлисты с ручным порядком. Байты аудио и обложек лежат
-- в S3 под storage_key, здесь — только сведения о них. Перечисления в CHECK
-- совпадают с тегами oneof в domain/music.

CREATE TABLE IF NOT EXISTS music_tracks (
    id             TEXT      PRIMARY KEY,
    owner_id       TEXT      NOT NULL,
    title          TEXT      NOT NULL CHECK (length(title) BETWEEN 1 AND 300),
    artist         TEXT      NOT NULL DEFAULT '' CHECK (length(artist) <= 300),
    album          TEXT      NOT NULL DEFAULT '' CHECK (length(album) <= 300),
    year           INTEGER   CHECK (year BETWEEN 0 AND 3000),
    track_no       INTEGER   CHECK (track_no >= 1),
    duration_ms    INTEGER   CHECK (duration_ms >= 0),
    -- [{"url": "...", "label": "..."}], до 10 — предел в domain/music
    links          JSONB     NOT NULL DEFAULT '[]',
    lyrics         TEXT      NOT NULL DEFAULT '' CHECK (length(lyrics) <= 50000),
    note           TEXT      NOT NULL DEFAULT '' CHECK (length(note) <= 20000),
    favorite       BOOLEAN   NOT NULL DEFAULT FALSE,
    play_count     INTEGER   NOT NULL DEFAULT 0,
    last_played_at TIMESTAMP,
    created_at     TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at     TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_music_tracks_owner ON music_tracks (owner_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_music_tracks_artist ON music_tracks (owner_id, lower(artist), lower(album));

CREATE TABLE IF NOT EXISTS music_files (
    id           TEXT      PRIMARY KEY,
    track_id     TEXT      NOT NULL REFERENCES music_tracks (id) ON DELETE CASCADE,
    owner_id     TEXT      NOT NULL,
    kind         TEXT      NOT NULL CHECK (kind IN ('audio', 'cover')),
    content_type TEXT      NOT NULL,
    size         BIGINT    NOT NULL,
    storage_key  TEXT      NOT NULL,
    created_at   TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE UNIQUE INDEX IF NOT EXISTS uq_music_files_kind ON music_files (track_id, kind);
-- подсчет квоты
CREATE INDEX IF NOT EXISTS idx_music_files_owner ON music_files (owner_id);

CREATE TABLE IF NOT EXISTS music_playlists (
    id          TEXT      PRIMARY KEY,
    owner_id    TEXT      NOT NULL,
    name        TEXT      NOT NULL CHECK (length(name) BETWEEN 1 AND 100),
    description TEXT      NOT NULL DEFAULT '' CHECK (length(description) <= 1000),
    color       TEXT      NOT NULL DEFAULT 'blue'
                CHECK (color IN ('gray', 'blue', 'green', 'yellow', 'orange', 'red', 'purple')),
    created_at  TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at  TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE UNIQUE INDEX IF NOT EXISTS uq_music_playlists_name ON music_playlists (owner_id, lower(name));

CREATE TABLE IF NOT EXISTS music_playlist_tracks (
    playlist_id TEXT      NOT NULL REFERENCES music_playlists (id) ON DELETE CASCADE,
    track_id    TEXT      NOT NULL REFERENCES music_tracks (id) ON DELETE CASCADE,
    position    INTEGER   NOT NULL,
    added_at    TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (playlist_id, track_id)
);
CREATE INDEX IF NOT EXISTS idx_music_playlist_tracks_pos ON music_playlist_tracks (playlist_id, position);
-- плейлисты трека в карточке
CREATE INDEX IF NOT EXISTS idx_music_playlist_tracks_track ON music_playlist_tracks (track_id);
