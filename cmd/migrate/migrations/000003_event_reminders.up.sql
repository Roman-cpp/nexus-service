-- Напоминания о мероприятиях. Строка — одно напоминание «за N минут»:
-- offset_minutes задает пользователь, fire_at — момент на шкале UTC,
-- посчитанный сервисом из даты, времени и пояса мероприятия. Мероприятие на
-- весь день отсчитывается от 09:00 своего первого дня.
-- TIMESTAMPTZ, а не TIMESTAMP, как у остальных таблиц: тут хранится именно
-- момент, и сравнивается он с NOW() воркера.
CREATE TABLE IF NOT EXISTS event_reminders (
    event_id       TEXT        NOT NULL REFERENCES events (id) ON DELETE CASCADE,
    offset_minutes INTEGER     NOT NULL CHECK (offset_minutes BETWEEN 0 AND 40320),
    fire_at        TIMESTAMPTZ NOT NULL,
    -- когда воркер забрал напоминание (отправил или пропустил как
    -- просроченное); NULL — еще ждет
    sent_at        TIMESTAMPTZ,
    PRIMARY KEY (event_id, offset_minutes)
);

-- выборка воркера: что пора отправить
CREATE INDEX IF NOT EXISTS idx_event_reminders_due
    ON event_reminders (fire_at) WHERE sent_at IS NULL;

-- Push-подписки устройств (Web Push). endpoint уникален глобально: это адрес
-- конкретного браузера у push-сервиса. Тот же браузер под другим аккаунтом
-- перезаписывает владельца, а не заводит вторую подписку — иначе уведомления
-- прошлого пользователя приходили бы на чужое устройство.
CREATE TABLE IF NOT EXISTS push_subscriptions (
    endpoint   TEXT        PRIMARY KEY,
    owner_id   TEXT        NOT NULL,
    p256dh     TEXT        NOT NULL,
    auth       TEXT        NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_push_subscriptions_owner ON push_subscriptions (owner_id);
