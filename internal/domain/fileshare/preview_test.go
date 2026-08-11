package fileshare

import (
	"bytes"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestResolveInlineType(t *testing.T) {
	tests := []struct {
		name        string
		fileName    string
		contentType string
		want        string
		wantOK      bool
	}{
		{"известный тип как есть", "photo.png", "image/png", "image/png", true},
		{"параметры типа отбрасываются", "a.pdf", "application/pdf; qs=0.5", "application/pdf", true},
		{"регистр не важен", "a.pdf", "APPLICATION/PDF", "application/pdf", true},
		{"octet-stream уточняется расширением", "clip.mp4", "application/octet-stream", "video/mp4", true},
		{"пустой тип уточняется расширением", "photo.jpg", "", "image/jpeg", true},
		{"битый заголовок уточняется расширением", "photo.jpg", "image/", "image/jpeg", true},

		// Ключевая защита: заявленный тип нельзя «исправить» расширением.
		// Иначе html-файл, переименованный в .png, ушёл бы inline как картинка.
		{"html с расширением картинки не проходит", "evil.png", "text/html", "", false},
		{"svg не отдаётся inline", "icon.svg", "image/svg+xml", "", false},

		// Текст здесь не распознаётся намеренно: им занимается DetectTextCharset.
		{"текст уходит в текстовый путь", "notes.txt", "text/plain", "", false},
		{"markdown уходит в текстовый путь", "readme.md", "text/markdown", "", false},
		{"неизвестное расширение", "archive.zip", "application/octet-stream", "", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := ResolveInlineType(tt.fileName, tt.contentType)
			if got != tt.want || ok != tt.wantOK {
				t.Errorf("ResolveInlineType(%q, %q) = (%q, %v), ожидалось (%q, %v)",
					tt.fileName, tt.contentType, got, ok, tt.want, tt.wantOK)
			}
		})
	}
}

func TestDetectTextCharset(t *testing.T) {
	// «Привет» в windows-1251 — невалидный UTF-8, но вполне читаемый текст.
	cp1251 := []byte{0xCF, 0xF0, 0xE8, 0xE2, 0xE5, 0xF2}

	tests := []struct {
		name   string
		sample []byte
		want   string
		wantOK bool
	}{
		{"пустой файл", nil, CharsetUTF8, true},
		{"ascii", []byte("package main\n"), CharsetUTF8, true},
		{"json", []byte(`{"a": 1}`), CharsetUTF8, true},
		{"utf-8 с кириллицей", []byte("Привет, мир\n"), CharsetUTF8, true},
		{"utf-8 с BOM", append([]byte{0xEF, 0xBB, 0xBF}, "текст"...), CharsetUTF8, true},
		{"utf-16le по BOM", []byte{0xFF, 0xFE, 'a', 0x00}, CharsetUTF16LE, true},
		{"utf-16be по BOM", []byte{0xFE, 0xFF, 0x00, 'a'}, CharsetUTF16BE, true},
		{"windows-1251", cp1251, CharsetCP1251, true},
		{"лог с ESC-раскраской", []byte("\x1b[31mERROR\x1b[0m готово\n"), CharsetUTF8, true},
		{"табы и переводы строк", []byte("a\tb\r\nc\v\f\n"), CharsetUTF8, true},

		{"нулевой байт — двоичное", []byte("MZ\x00\x00binary"), "", false},
		{"png", []byte("\x89PNG\r\n\x1a\n\x00\x00"), "", false},
		{"сплошь управляющие байты", bytes.Repeat([]byte{0x01, 0x02, 0x03, 0x04}, 16), "", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := DetectTextCharset(tt.sample)
			if got != tt.want || ok != tt.wantOK {
				t.Errorf("DetectTextCharset(%q) = (%q, %v), ожидалось (%q, %v)",
					tt.sample, got, ok, tt.want, tt.wantOK)
			}
		})
	}
}

// Символ, разрубленный границей выборки, не должен уводить файл в cp1251:
// иначе кодировка зависела бы от того, куда попала 8-килобайтная граница.
func TestDetectTextCharsetTruncatedRune(t *testing.T) {
	text := []byte(strings.Repeat("я", TextSampleSize))

	for cut := TextSampleSize - 4; cut <= TextSampleSize; cut++ {
		sample := text[:cut]
		got, ok := DetectTextCharset(sample)
		if !ok || got != CharsetUTF8 {
			complete := utf8.Valid(sample)
			t.Errorf("срез в %d байт (символ целый: %v) = (%q, %v), ожидалось (%q, true)",
				cut, complete, got, ok, CharsetUTF8)
		}
	}
}

// Двоичное содержимое без единого нулевого байта ловится только долей
// управляющих символов — проверяем, что порог действительно срабатывает.
func TestDetectTextCharsetControlRatio(t *testing.T) {
	mostlyText := append([]byte(strings.Repeat("a", 100)), 0x01, 0x02)
	if _, ok := DetectTextCharset(mostlyText); !ok {
		t.Error("текст с парой управляющих байтов должен считаться текстом")
	}

	mostlyControl := append([]byte(strings.Repeat("a", 10)), bytes.Repeat([]byte{0x01}, 90)...)
	if _, ok := DetectTextCharset(mostlyControl); ok {
		t.Error("содержимое из управляющих байтов должно считаться двоичным")
	}
}
