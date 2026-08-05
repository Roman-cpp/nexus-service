package sqlite

import (
	"database/sql"
	"strings"

	"github.com/mattn/go-sqlite3"
)

// driverName собственная регистрация драйвера: встроенные в SQLite lower()/upper()
// приводят регистр только у ASCII, а заметки пишутся по-русски — поиск по
// подстроке без своей функции был бы для кириллицы регистрозависимым.
const driverName = "sqlite3_nexus"

func init() {
	sql.Register(driverName, &sqlite3.SQLiteDriver{
		ConnectHook: func(conn *sqlite3.SQLiteConn) error {
			return conn.RegisterFunc("unicode_lower", strings.ToLower, true)
		},
	})
}

func NewDB(dsn string) (*sql.DB, error) {
	return sql.Open(driverName, dsn)
}
