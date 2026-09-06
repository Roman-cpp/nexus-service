package validation

import (
	"reflect"
	"strconv"
	"strings"

	"github.com/go-playground/validator/v10"
)

// defaultMessage текст ошибки по нарушенному правилу. Тексты общие для всех
// ресурсов: клиент ориентируется на code ответа и path поля, а сообщение
// показывает пользователю как есть. Где нужна своя формулировка — она задается
// тегом msg у поля.
func defaultMessage(fe validator.FieldError) string {
	param := fe.Param()

	switch fe.ActualTag() {
	case "required", "required_with", "required_without", "notblank":
		return "Поле обязательно"
	case "min":
		return "Минимум " + limit(fe, param)
	case "max":
		return "Максимум " + limit(fe, param)
	case "len":
		return "Ровно " + limit(fe, param)
	case "gte":
		return "Минимум " + param
	case "lte":
		return "Максимум " + param
	case "gt":
		return "Больше " + param
	case "lt":
		return "Меньше " + param
	case "oneof":
		// параметр oneof — значения через пробел
		return "Допустимые значения: " + strings.Join(strings.Fields(param), ", ")
	case "url", "uri", "http_url":
		return "Ожидается ссылка http или https"
	case "uuid", "uuid4":
		return "Ожидается идентификатор в формате UUID"
	case "datetime":
		return "Ожидается дата в формате " + humanLayout(param)
	case "email":
		return "Ожидается адрес электронной почты"
	case "filename":
		return "Недопустимое имя файла"
	}

	return "Некорректное значение"
}

// limit предел для сообщения: у строк он задан в символах, у чисел это само
// значение.
func limit(fe validator.FieldError, param string) string {
	if fe.Kind() != reflect.String {
		return param
	}

	n, err := strconv.Atoi(param)
	if err != nil {
		return param + " символов"
	}
	return param + " " + plural(n, "символ", "символа", "символов")
}

func plural(n int, one, few, many string) string {
	if n%100 >= 11 && n%100 <= 14 {
		return many
	}
	switch n % 10 {
	case 1:
		return one
	case 2, 3, 4:
		return few
	}
	return many
}

// layoutFormat переводит раскладку времени Go в привычную клиенту запись:
// 2006-01-02 — это YYYY-MM-DD.
var layoutFormat = strings.NewReplacer(
	"2006", "YYYY",
	"01", "MM",
	"02", "DD",
	"15", "HH",
	"04", "mm",
	"05", "ss",
)

func humanLayout(layout string) string {
	return layoutFormat.Replace(layout)
}
