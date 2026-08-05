// Package validation содержит примитивы проверки и нормализации пользовательского
// ввода, общие для доменов сервиса: ошибку с указанием поля (уходит в details
// ответа), нормализацию текста и проверку формата идентификатора.
package validation

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Error ошибка валидации одного поля. Path совпадает с именем поля в JSON-теле
// или query-параметре — он отдается клиенту в details ответа.
type Error struct {
	Path    string
	Message string
}

// New создает ошибку валидации поля path.
func New(path, message string) *Error {
	return &Error{Path: path, Message: message}
}

func (e *Error) Error() string {
	return fmt.Sprintf("%s: %s", e.Path, e.Message)
}

// StripControl вырезает управляющие символы, сохраняя переводы строк и табуляцию:
// текст хранится и отдается как plain text, но не должен ломать вывод у клиента.
func StripControl(s string) string {
	return strings.Map(func(r rune) rune {
		switch r {
		case '\n', '\r', '\t':
			return r
		}
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
}

// Length длина в символах Unicode: лимиты полей заданы в символах, а не в байтах —
// тексты кириллические, возможны эмодзи.
func Length(s string) int {
	return utf8.RuneCountInString(s)
}

// IsUUID проверяет каноническую форму идентификатора 8-4-4-4-12 hex.
func IsUUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch i {
		case 8, 13, 18, 23:
			if c != '-' {
				return false
			}
		default:
			if !isHex(c) {
				return false
			}
		}
	}
	return true
}

func isHex(c byte) bool {
	return (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
}
