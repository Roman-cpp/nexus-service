// Package validation единый механизм проверки пользовательского ввода поверх
// github.com/go-playground/validator/v10.
//
// Правила описываются тегами прямо на полях DTO:
//
//   - validate — правила валидатора;
//   - field — имя поля так, как его прислал клиент: оно уходит в details
//     ответа (если тега нет, берется json, затем имя поля в snake_case);
//   - msg — свой текст вместо стандартного, по правилу; несколько правил
//     разделяются точкой с запятой.
//
// Например:
//
//	type CreateDTO struct {
//		Title string `field:"title" validate:"required,max=200" msg:"required=Заголовок обязателен"`
//	}
//
// Struct возвращает Errors — все непрошедшие поля разом; обработчик достает
// их через errors.As и раскладывает в details ответа. Правила, которым нужно
// несколько полей сразу («передайте хотя бы одно»), тегом не выражаются и
// остаются кодом в Validate: для них есть New.
package validation

import (
	"errors"
	"reflect"
	"strings"
	"sync"
	"unicode"

	"github.com/go-playground/validator/v10"
)

// ruleCustom правило ошибки, собранной вручную через New, а не валидатором.
const ruleCustom = "custom"

// FieldError поле, не прошедшее проверку.
type FieldError struct {
	// Path имя поля в JSON-теле или query-параметре — оно отдается клиенту
	// в details ответа
	Path string
	// Rule нарушенное правило (required, max, oneof ...). По нему домен
	// переводит ошибку в свою sentinel-ошибку, когда обработчик разбирает
	// именно их
	Rule string
	// Message текст для пользователя
	Message string
}

// Errors ошибка валидации. Валидатор проверяет структуру целиком, поэтому
// клиент получает все проблемные поля разом, а не первое из них.
type Errors []FieldError

func (e Errors) Error() string {
	parts := make([]string, 0, len(e))
	for _, f := range e {
		parts = append(parts, f.Path+": "+f.Message)
	}
	return strings.Join(parts, "; ")
}

// New ошибка одного поля для правил, которые не выражаются тегом.
func New(path, message string) Errors {
	return Errors{{Path: path, Rule: ruleCustom, Message: message}}
}

// Struct проверяет структуру по тегам validate.
func Struct(s any) error {
	err := validate.Struct(s)
	if err == nil {
		return nil
	}

	var fields validator.ValidationErrors
	if !errors.As(err, &fields) {
		// не структура на входе: дефект кода, а не ввода — пусть уходит
		// в 500, а не в 400 клиенту
		return err
	}

	custom := customMessages(reflect.TypeOf(s))
	out := make(Errors, 0, len(fields))
	for _, fe := range fields {
		rule := fe.ActualTag()
		message, ok := custom[fe.StructField()][rule]
		if !ok {
			message = defaultMessage(fe)
		}
		out = append(out, FieldError{Path: fe.Field(), Rule: rule, Message: message})
	}
	return out
}

// Var проверяет одиночное значение — параметр пути или query-строки, у
// которого своей структуры нет. path уходит клиенту в details, rules — те же
// правила, что и в теге validate. Строка правил собирается в рантайме,
// поэтому пределы из констант подставляются в нее напрямую.
func Var(value any, path, rules string) error {
	err := validate.Var(value, rules)
	if err == nil {
		return nil
	}

	var fields validator.ValidationErrors
	if !errors.As(err, &fields) {
		return err
	}

	out := make(Errors, 0, len(fields))
	for _, fe := range fields {
		out = append(out, FieldError{Path: path, Rule: fe.ActualTag(), Message: defaultMessage(fe)})
	}
	return out
}

// validate общий экземпляр валидатора: он кеширует разбор тегов по типам,
// поэтому создается один раз на процесс.
var validate = newValidator()

func newValidator() *validator.Validate {
	v := validator.New(validator.WithRequiredStructEnabled())
	v.RegisterTagNameFunc(fieldName)

	// required пропускает строку из одних пробелов, а для заголовка или
	// имени это тот же самый пустой ввод
	mustRegister(v, "notblank", notBlank)
	// имя файла не должно уводить запись из своей директории при отдаче
	// и ломать заголовок Content-Disposition
	mustRegister(v, "filename", isFileName)

	return v
}

func mustRegister(v *validator.Validate, tag string, fn validator.Func) {
	if err := v.RegisterValidation(tag, fn); err != nil {
		panic("validation: правило " + tag + ": " + err.Error())
	}
}

func notBlank(fl validator.FieldLevel) bool {
	return strings.TrimSpace(fl.Field().String()) != ""
}

func isFileName(fl validator.FieldLevel) bool {
	name := fl.Field().String()
	if name == "." || name == ".." {
		return false
	}
	return !strings.ContainsAny(name, `/\`)
}

// fieldName имя поля для ответа клиенту.
func fieldName(field reflect.StructField) string {
	if name := field.Tag.Get("field"); name != "" {
		return name
	}
	if name, _, _ := strings.Cut(field.Tag.Get("json"), ","); name != "" && name != "-" {
		return name
	}
	return snakeCase(field.Name)
}

func snakeCase(name string) string {
	var b strings.Builder
	for i, r := range name {
		if unicode.IsUpper(r) {
			if i > 0 {
				b.WriteByte('_')
			}
			r = unicode.ToLower(r)
		}
		b.WriteRune(r)
	}
	return b.String()
}

// messageCache разобранные теги msg по типам структур: reflect.Type ->
// map[поле]map[правило]текст. Теги у типа не меняются, разбирать их на
// каждый запрос незачем. Берется верхний уровень структуры — вложенных DTO
// у ресурсов нет.
var messageCache sync.Map

func customMessages(t reflect.Type) map[string]map[string]string {
	for t != nil && t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t == nil || t.Kind() != reflect.Struct {
		return nil
	}

	if cached, ok := messageCache.Load(t); ok {
		return cached.(map[string]map[string]string)
	}

	messages := make(map[string]map[string]string)
	for i := range t.NumField() {
		field := t.Field(i)
		tag := field.Tag.Get("msg")
		if tag == "" {
			continue
		}

		byRule := make(map[string]string)
		for _, pair := range strings.Split(tag, ";") {
			rule, text, ok := strings.Cut(pair, "=")
			if !ok {
				continue
			}
			byRule[strings.TrimSpace(rule)] = strings.TrimSpace(text)
		}
		messages[field.Name] = byRule
	}

	messageCache.Store(t, messages)
	return messages
}

// StripControl вырезает управляющие символы, сохраняя переводы строк и табуляцию:
// текст хранится и отдается как plain text, но не должен ломать вывод у клиента.
// Нормализация — отдельный шаг: валидатор значения не правит, он их только
// проверяет, поэтому Normalize у DTO вызывается до Validate.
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
