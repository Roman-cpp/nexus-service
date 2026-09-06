package validation_test

import (
	"errors"
	"testing"

	"nexus/pkg/validation"
)

type createDTO struct {
	Title  string  `field:"title" validate:"required,max=200" msg:"required=Заголовок обязателен"`
	Text   string  `field:"text" validate:"max=3"`
	Status *string `field:"status" validate:"omitnil,oneof=todo done"`
	File   *string `field:"file_name" validate:"omitnil,notblank,filename"`
	Nested string  `validate:"notblank"`
}

func ptr(s string) *string { return &s }

func fields(t *testing.T, err error) validation.Errors {
	t.Helper()

	var invalid validation.Errors
	if !errors.As(err, &invalid) {
		t.Fatalf("ожидалась ошибка валидации, получено %v", err)
	}
	return invalid
}

// поля с nil-указателями пропускаются, остальные проверяются
func TestStructValid(t *testing.T) {
	dto := createDTO{Title: "Заголовок", Text: "абв", Nested: "x"}
	if err := validation.Struct(dto); err != nil {
		t.Fatalf("неожиданная ошибка: %v", err)
	}
}

func TestStructMessages(t *testing.T) {
	tests := []struct {
		name    string
		dto     createDTO
		path    string
		rule    string
		message string
	}{
		{
			name:    "свой текст из тега msg",
			dto:     createDTO{Nested: "x"},
			path:    "title",
			rule:    "required",
			message: "Заголовок обязателен",
		},
		{
			name:    "длина в символах, а не в байтах",
			dto:     createDTO{Title: "t", Text: "абвг", Nested: "x"},
			path:    "text",
			rule:    "max",
			message: "Максимум 3 символа",
		},
		{
			name:    "перечисление допустимых значений",
			dto:     createDTO{Title: "t", Status: ptr("wip"), Nested: "x"},
			path:    "status",
			rule:    "oneof",
			message: "Допустимые значения: todo, done",
		},
		{
			name:    "переданное пустым поле — ошибка, непереданное — нет",
			dto:     createDTO{Title: "t", File: ptr(""), Nested: "x"},
			path:    "file_name",
			rule:    "notblank",
			message: "Поле обязательно",
		},
		{
			name:    "разделители пути в имени файла",
			dto:     createDTO{Title: "t", File: ptr("../etc/passwd"), Nested: "x"},
			path:    "file_name",
			rule:    "filename",
			message: "Недопустимое имя файла",
		},
		{
			name:    "строка из пробелов — тот же пустой ввод",
			dto:     createDTO{Title: "t", Nested: "   "},
			path:    "nested",
			rule:    "notblank",
			message: "Поле обязательно",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			invalid := fields(t, validation.Struct(tt.dto))
			if len(invalid) != 1 {
				t.Fatalf("ожидалось одно поле, получено %v", invalid)
			}
			got := invalid[0]
			if got.Path != tt.path || got.Rule != tt.rule || got.Message != tt.message {
				t.Fatalf("получено %+v, ожидалось {%s %s %s}", got, tt.path, tt.rule, tt.message)
			}
		})
	}
}

// клиент подсвечивает все проблемные поля сразу, поэтому проверка не
// останавливается на первом
func TestStructReportsEveryField(t *testing.T) {
	invalid := fields(t, validation.Struct(createDTO{Text: "абвг", Nested: "x"}))

	paths := make([]string, 0, len(invalid))
	for _, field := range invalid {
		paths = append(paths, field.Path)
	}
	if len(paths) != 2 || paths[0] != "title" || paths[1] != "text" {
		t.Fatalf("получены поля %v, ожидались [title text]", paths)
	}
}

func TestVar(t *testing.T) {
	tests := []struct {
		name    string
		value   any
		path    string
		rules   string
		message string
	}{
		{name: "идентификатор", value: "not-a-uuid", path: "id", rules: "uuid", message: "Ожидается идентификатор в формате UUID"},
		{name: "дата", value: "2026-8-2", path: "from", rules: "datetime=2006-01-02", message: "Ожидается дата в формате YYYY-MM-DD"},
		{name: "предел числа", value: 500, path: "limit", rules: "lte=200", message: "Максимум 200"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			invalid := fields(t, validation.Var(tt.value, tt.path, tt.rules))
			if invalid[0].Path != tt.path || invalid[0].Message != tt.message {
				t.Fatalf("получено %+v, ожидалось {%s %s}", invalid[0], tt.path, tt.message)
			}
		})
	}

	if err := validation.Var("1d8f0c4e-77f1-4a0e-9a3d-2b6c5f0a1e77", "id", "uuid"); err != nil {
		t.Fatalf("неожиданная ошибка: %v", err)
	}
}

func TestNew(t *testing.T) {
	invalid := fields(t, validation.New("body", "Нужно передать хотя бы одно поле"))
	if invalid[0].Path != "body" || invalid[0].Message != "Нужно передать хотя бы одно поле" {
		t.Fatalf("получено %+v", invalid[0])
	}
}

func TestStripControl(t *testing.T) {
	got := validation.StripControl("а\x00б\nв\tг\x07")
	if got != "аб\nв\tг" {
		t.Fatalf("получено %q", got)
	}
}
