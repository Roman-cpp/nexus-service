package postgres

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

func NewPool(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
	return pgxpool.New(ctx, dsn)
}

// rebind заменяет позиционные плейсхолдеры "?" (в стиле database/sql) на
// нумерованные $1, $2, ... — их понимает протокол Postgres. Часть запросов в
// этом пакете собирается из кусков с "?" при переменном числе аргументов
// (WHERE-условия по фильтрам), поэтому проще переписать нумерацию здесь, чем
// считать её вручную в каждом месте сборки.
func rebind(query string) string {
	var b strings.Builder
	n := 0
	for _, r := range query {
		if r == '?' {
			n++
			b.WriteByte('$')
			b.WriteString(strconv.Itoa(n))
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// isUniqueViolation проверяет код ошибки Postgres unique_violation (23505).
func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code == "23505"
	}
	return false
}

// affectedOne приводит «строка не тронута» к вызывающей стороне: 0 строк
// значит запись не найдена (или принадлежит другому владельцу) — снаружи эти
// случаи неразличимы.
func affectedOne(tag pgconn.CommandTag) bool {
	return tag.RowsAffected() > 0
}
