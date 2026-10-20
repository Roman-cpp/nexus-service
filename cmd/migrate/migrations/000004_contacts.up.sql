-- Книга контактов. Каналы связи — телефоны, почты, мессенджеры, адреса —
-- JSONB-массивы в самой строке, а не отдельные таблицы: контакт читается и
-- сохраняется целиком, порядок каналов задает пользователь, а поиск по ним
-- идет по тексту массива.
CREATE TABLE IF NOT EXISTS contacts (
    id            TEXT        PRIMARY KEY,
    owner_id      TEXT        NOT NULL,
    first_name    TEXT        NOT NULL DEFAULT '',
    last_name     TEXT        NOT NULL DEFAULT '',
    company       TEXT        NOT NULL DEFAULT '',
    position      TEXT        NOT NULL DEFAULT '',
    -- [{"label": "мобильный", "value": "+7 999 123-45-67"}, ...]
    phones        JSONB       NOT NULL DEFAULT '[]',
    emails        JSONB       NOT NULL DEFAULT '[]',
    -- [{"type": "telegram", "value": "@nick"}, ...]
    messengers    JSONB       NOT NULL DEFAULT '[]',
    addresses     JSONB       NOT NULL DEFAULT '[]',
    tags          TEXT[]      NOT NULL DEFAULT '{}',
    note          TEXT        NOT NULL DEFAULT '',
    favorite      BOOLEAN     NOT NULL DEFAULT FALSE,
    -- 'YYYY-MM-DD' или '--MM-DD', если год неизвестен (как BDAY в vCard).
    -- Строкой по той же причине, что даты мероприятий: DATE уехал бы на
    -- соседний день у пользователей с TZ != UTC
    birthday      TEXT,
    -- напоминание о дне рождения: за сколько дней (0 — в сам день, в 09:00
    -- по time_zone); NULL — не напоминать
    birthday_remind_days INTEGER CHECK (birthday_remind_days BETWEEN 0 AND 30),
    time_zone     TEXT        NOT NULL DEFAULT 'UTC',
    -- следующий момент напоминания; воркер сдвигает его на год вперед
    birthday_next_fire_at TIMESTAMPTZ,
    -- ключ фото в хранилище; версия — для кеша в браузере
    photo_key     TEXT,
    photo_version BIGINT      NOT NULL DEFAULT 0,
    created_at    TIMESTAMP   NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at    TIMESTAMP   NOT NULL DEFAULT CURRENT_TIMESTAMP,
    -- хоть что-то, чем контакт можно назвать
    CHECK (first_name <> '' OR last_name <> '' OR company <> '')
);

CREATE INDEX IF NOT EXISTS idx_contacts_owner ON contacts (owner_id);
-- фильтр по тегу: tags @> ARRAY['Работа']
CREATE INDEX IF NOT EXISTS idx_contacts_tags ON contacts USING GIN (tags);
-- выборка воркера напоминаний
CREATE INDEX IF NOT EXISTS idx_contacts_birthday_due
    ON contacts (birthday_next_fire_at) WHERE birthday_next_fire_at IS NOT NULL;
