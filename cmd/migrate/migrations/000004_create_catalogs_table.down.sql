DROP INDEX IF EXISTS idx_file_shares_catalog_id;
ALTER TABLE file_shares DROP COLUMN catalog_id;
DROP TABLE IF EXISTS catalogs;
