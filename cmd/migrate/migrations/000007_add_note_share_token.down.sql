DROP INDEX IF EXISTS idx_notes_share_token;

ALTER TABLE notes DROP COLUMN shared_at;
ALTER TABLE notes DROP COLUMN share_token;
