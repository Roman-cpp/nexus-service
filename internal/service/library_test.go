package service

import "testing"

func TestHasPDFHeader(t *testing.T) {
	cases := []struct {
		name string
		head string
		want bool
	}{
		{"с начала файла", "%PDF-1.7\n%âãÏÓ\n1 0 obj", true},
		{"PDF 2.0", "%PDF-2.0\n", true},
		{"мусор строкой выше", "garbage from a mailer\r\n%PDF-1.4\n", true},
		{"подстрока в тексте", `data = b"%PDF-1.4\n"`, false},
		{"без версии", "%PDF-\n", false},
		{"обрезано на сигнатуре", "%PDF-1", false},
		{"пусто", "", false},
		{"картинка", "\x89PNG\r\n\x1a\n", false},
	}
	for _, c := range cases {
		if got := hasPDFHeader([]byte(c.head)); got != c.want {
			t.Errorf("%s: hasPDFHeader(%q) = %v, want %v", c.name, c.head, got, c.want)
		}
	}
}
