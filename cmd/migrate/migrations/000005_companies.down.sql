-- Обратно: название компании снова текстом у контакта.
ALTER TABLE contacts ADD COLUMN IF NOT EXISTS company TEXT NOT NULL DEFAULT '';
UPDATE contacts c SET company = co.name FROM companies co WHERE co.id = c.company_id;
ALTER TABLE contacts DROP CONSTRAINT IF EXISTS contacts_name_check;
ALTER TABLE contacts ADD CONSTRAINT contacts_check
    CHECK (first_name <> '' OR last_name <> '' OR company <> '');
ALTER TABLE contacts DROP COLUMN IF EXISTS company_id;

DROP TABLE IF EXISTS company_interactions;
DROP TABLE IF EXISTS companies;
