-- Мероприятия: события, на которые пользователь собирается. Дата и время
-- хранятся «по часам на стене» — TEXT 'YYYY-MM-DD' и 'HH:MM', как в
-- calendar_notes: в DATE/TIMESTAMP драйвер разбирал бы их в time.Time и
-- уводил мероприятие на соседний день у пользователей с TZ != UTC.
-- time_zone — пояс, в котором мероприятие заведено; по нему считается
-- момент срабатывания напоминаний.
CREATE TABLE IF NOT EXISTS events (
    id         TEXT      PRIMARY KEY,
    owner_id   TEXT      NOT NULL,
    title      TEXT      NOT NULL CHECK (length(title) BETWEEN 1 AND 200),
    starts_on  TEXT      NOT NULL,
    ends_on    TEXT      NOT NULL,
    -- NULL у start_time — мероприятие на весь день
    start_time TEXT,
    end_time   TEXT,
    time_zone  TEXT      NOT NULL,
    place      TEXT      NOT NULL DEFAULT '',
    place_url  TEXT      NOT NULL DEFAULT '',
    note       TEXT      NOT NULL DEFAULT '',
    status     TEXT      NOT NULL DEFAULT 'planned'
               CHECK (status IN ('planned', 'going', 'attended', 'cancelled')),
    -- каталог «Диска», куда ложатся файлы, загруженные из мероприятия.
    -- Заводится при первой загрузке; удалили каталог в «Диске» — следующая
    -- загрузка заведет новый
    catalog_id TEXT      REFERENCES catalogs (id) ON DELETE SET NULL,
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    -- сравнение строк: у ISO-дат лексикографический порядок совпадает с
    -- хронологическим
    CHECK (ends_on >= starts_on),
    CHECK (end_time IS NULL OR start_time IS NOT NULL)
);

-- выборка по диапазону дат (календарь, «Предстоящие», «Прошедшие»)
CREATE INDEX IF NOT EXISTS idx_events_owner_starts_on ON events (owner_id, starts_on);
CREATE INDEX IF NOT EXISTS idx_events_owner_ends_on ON events (owner_id, ends_on);

-- Файлы мероприятия — ссылки на записи «Диска», своего хранилища нет.
-- Файл удалили из «Диска» — пропадает и из мероприятия; мероприятие
-- удалили — файлы в «Диске» остаются (их удаление — отдельное решение).
CREATE TABLE IF NOT EXISTS event_files (
    event_id   TEXT      NOT NULL REFERENCES events (id) ON DELETE CASCADE,
    file_id    TEXT      NOT NULL REFERENCES file_shares (id) ON DELETE CASCADE,
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (event_id, file_id)
);

-- каскад при удалении файла из «Диска» ищет связи по file_id
CREATE INDEX IF NOT EXISTS idx_event_files_file_id ON event_files (file_id);
