package postgres

import "strings"

// likeEscape экранирует служебные символы LIKE/ILIKE в пользовательском вводе:
// без этого «50%» в поисковом запросе матчил бы что угодно.
// Запросы используют его вместе с ESCAPE '\'.
var likeEscape = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// likePattern собирает шаблон подстроки для LIKE/ILIKE ... ESCAPE '\'.
func likePattern(q string) string {
	return "%" + likeEscape.Replace(q) + "%"
}

func totalPages(total, limit int) int {
	if limit <= 0 {
		return 0
	}
	pages := total / limit
	if total%limit != 0 {
		pages++
	}
	return pages
}
