package migrations

import "database/sql"

type SQLiteClipboard struct {
	db *sql.DB
}

func ClipboardMigration(db *sql.DB) *SQLiteClipboard {
	m := &SQLiteClipboard{db: db}
	if err := m.createTable(); err != nil {
		db.Close()
		return nil
	}
	return m
}

func (m *SQLiteClipboard) createTable() error {
	query := `
	CREATE TABLE IF NOT EXISTS clipboards (
		id         TEXT     PRIMARY KEY,
		message    TEXT     NOT NULL,
		created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
		updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
	);
	CREATE INDEX IF NOT EXISTS idx_clipboards_created_at ON clipboards(created_at);
	`
	_, err := m.db.Exec(query)
	return err
}
