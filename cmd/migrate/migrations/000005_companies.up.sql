-- Справочник компаний. Каналы связи — как у контактов (JSONB-массивы с
-- метками), реквизиты — одним JSONB: их читают и правят целиком, а искать
-- нужно только по ИНН.
CREATE TABLE IF NOT EXISTS companies (
    id           TEXT      PRIMARY KEY,
    owner_id     TEXT      NOT NULL,
    name         TEXT      NOT NULL CHECK (length(name) BETWEEN 1 AND 200),
    website      TEXT      NOT NULL DEFAULT '',
    industry     TEXT      NOT NULL DEFAULT '',
    -- Markdown: чем занимается компания
    description  TEXT      NOT NULL DEFAULT '',
    phones       JSONB     NOT NULL DEFAULT '[]',
    emails       JSONB     NOT NULL DEFAULT '[]',
    messengers   JSONB     NOT NULL DEFAULT '[]',
    addresses    JSONB     NOT NULL DEFAULT '[]',
    tags         TEXT[]    NOT NULL DEFAULT '{}',
    -- кем компания приходится пользователю; '' — не указано
    relation     TEXT      NOT NULL DEFAULT ''
                 CHECK (relation IN ('', 'client', 'partner', 'supplier', 'contractor', 'employer', 'competitor', 'other')),
    -- {"legal_name", "inn", "kpp", "ogrn", "legal_address", "bank_name", "bik", "account", "corr_account"}
    requisites   JSONB     NOT NULL DEFAULT '{}',
    logo_key     TEXT,
    logo_version BIGINT    NOT NULL DEFAULT 0,
    created_at   TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at   TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- Название уникально у владельца без учета регистра: по нему контакт
-- привязывается к компании, когда ее вписывают текстом, и двум «Яндексам»
-- не из чего было бы выбрать.
CREATE UNIQUE INDEX IF NOT EXISTS uq_companies_owner_name ON companies (owner_id, lower(name));
CREATE INDEX IF NOT EXISTS idx_companies_tags ON companies USING GIN (tags);

-- Журнал взаимодействий: звонки, встречи, письма. День — строкой, как у
-- мероприятий; contact_id — с кем (необязательно).
CREATE TABLE IF NOT EXISTS company_interactions (
    id          TEXT      PRIMARY KEY,
    company_id  TEXT      NOT NULL REFERENCES companies (id) ON DELETE CASCADE,
    owner_id    TEXT      NOT NULL,
    happened_on TEXT      NOT NULL,
    kind        TEXT      NOT NULL CHECK (kind IN ('call', 'meeting', 'email', 'message', 'note')),
    text        TEXT      NOT NULL CHECK (length(text) BETWEEN 1 AND 5000),
    contact_id  TEXT      REFERENCES contacts (id) ON DELETE SET NULL,
    created_at  TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_company_interactions_company
    ON company_interactions (company_id, happened_on DESC, created_at DESC);

-- Контакты: текстовое поле «Компания» становится связью.
ALTER TABLE contacts ADD COLUMN IF NOT EXISTS company_id TEXT REFERENCES companies (id) ON DELETE SET NULL;
CREATE INDEX IF NOT EXISTS idx_contacts_company ON contacts (company_id);

-- Перенос: каждое разное название (без учета регистра и пробелов по краям)
-- становится компанией владельца, контакты привязываются к ней. Из
-- нескольких написаний одного названия берется любое — min().
INSERT INTO companies (id, owner_id, name)
SELECT gen_random_uuid()::text, owner_id, min(btrim(company))
  FROM contacts
 WHERE btrim(company) <> ''
 GROUP BY owner_id, lower(btrim(company))
ON CONFLICT DO NOTHING;

UPDATE contacts c
   SET company_id = co.id
  FROM companies co
 WHERE co.owner_id = c.owner_id
   AND lower(co.name) = lower(btrim(c.company))
   AND btrim(c.company) <> '';

-- контакт без имени теперь держится на связи с компанией
ALTER TABLE contacts DROP CONSTRAINT IF EXISTS contacts_check;
ALTER TABLE contacts DROP COLUMN IF EXISTS company;
ALTER TABLE contacts ADD CONSTRAINT contacts_name_check
    CHECK (first_name <> '' OR last_name <> '' OR company_id IS NOT NULL);
