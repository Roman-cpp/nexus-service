package wiki

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"
)

// TestParseLinksFixture гоняет разбор [[…]] на общих примерах ui-kit.
// testdata/wiki-links.json — копия packages/ui-kit/src/obsidian/fixtures/
// wiki-links.json: поменялись примеры там — скопировать сюда.
func TestParseLinksFixture(t *testing.T) {
	raw, err := os.ReadFile("testdata/wiki-links.json")
	if err != nil {
		t.Fatal(err)
	}
	type fixtureLink struct {
		Embed   bool    `json:"embed"`
		Target  string  `json:"target"`
		Heading *string `json:"heading"`
		Alias   *string `json:"alias"`
	}
	var fixture struct {
		Cases []struct {
			Text  string        `json:"text"`
			Links []fixtureLink `json:"links"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	if len(fixture.Cases) == 0 {
		t.Fatal("в фикстуре нет примеров")
	}

	deref := func(s *string) string {
		if s == nil {
			return ""
		}
		return *s
	}
	for _, c := range fixture.Cases {
		want := []Link{}
		for _, l := range c.Links {
			want = append(want, Link{Embed: l.Embed, Target: l.Target, Heading: deref(l.Heading), Alias: deref(l.Alias)})
		}
		got := append([]Link{}, ParseLinks(c.Text)...)
		if !reflect.DeepEqual(got, want) {
			t.Errorf("ParseLinks(%q) =\n %+v\nwant\n %+v", c.Text, got, want)
		}
	}
}

func TestParseLinksCode(t *testing.T) {
	text := "до [[А]]\n```md\n[[Б]] ![[в.png]]\n```\n~~~~\n[[Г]]\n~~~\n[[Д]]\n~~~~\nпосле ``[[Е]]`` и `[[Ж]]` [[З]]"
	var targets []string
	for _, l := range ParseLinks(text) {
		targets = append(targets, l.Target)
	}
	if want := []string{"А", "З"}; !reflect.DeepEqual(targets, want) {
		t.Errorf("targets = %v, want %v", targets, want)
	}
}

func TestReferencesFile(t *testing.T) {
	yes := []string{
		"![[схема.png]]",
		"текст ![[Схема.PNG|300]] текст",
		"[[схема.png]]",
		"![[_attachments/схема.png]]",
		"![](_attachments/схема.png)",
		"![подпись](<_attachments/схема.png>)",
		"![](%D1%81%D1%85%D0%B5%D0%BC%D0%B0.png)",
		"[скачать](схема.png)",
	}
	for _, text := range yes {
		if !ReferencesFile(text, "схема.png") {
			t.Errorf("ReferencesFile(%q) = false, want true", text)
		}
	}
	no := []string{
		"схема.png",
		"`![[схема.png]]`",
		"![[схема.png.png]]",
		"![[другая.png]]",
		"![](https://example.com/схема.png)",
		"```\n![[схема.png]]\n```",
	}
	for _, text := range no {
		if ReferencesFile(text, "схема.png") {
			t.Errorf("ReferencesFile(%q) = true, want false", text)
		}
	}
}

func TestAttachmentName(t *testing.T) {
	tests := map[string]string{
		"схема.png":            "схема.png",
		"Снимок 12:30.PNG":     "Снимок 12-30.png",
		"C:\\fakepath\\a.jpg":  "a.jpg",
		".hidden.png":          "hidden.png",
		".png":                 "Без названия.png",
		"  два   пробела .gif": "два пробела.gif",
		"a#b[c].webp":          "a-b-c-.webp",
	}
	for in, want := range tests {
		if got := AttachmentName(in); got != want {
			t.Errorf("AttachmentName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestValidateAttachmentName(t *testing.T) {
	for _, name := range []string{"схема.png", "a.JPG", "logo.svg", "x y.webp"} {
		if err := ValidateAttachmentName(name); err != nil {
			t.Errorf("ValidateAttachmentName(%q) = %v, want ok", name, err)
		}
	}
	for _, name := range []string{"", "схема", "схема.pdf", ".png", "a/b.png", "a#b.png", ".скрытая.png"} {
		if err := ValidateAttachmentName(name); err == nil {
			t.Errorf("ValidateAttachmentName(%q) = ok, want error", name)
		}
	}
}

func TestUniqueAttachmentName(t *testing.T) {
	taken := map[string]bool{"схема.png": true, "схема (2).png": true}
	if got := UniqueAttachmentName("Схема.png", taken); got != "Схема (3).png" {
		t.Errorf("got %q", got)
	}
	if got := UniqueAttachmentName("новая.png", taken); got != "новая.png" {
		t.Errorf("got %q", got)
	}
}

func TestSniffImage(t *testing.T) {
	png := []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR")
	tests := []struct {
		name string
		head []byte
		want string
	}{
		{"a.png", png, "image/png"},
		// растр с «чужим» расширением — тип по содержимому
		{"a.jpg", png, "image/png"},
		{"a.png", []byte("<html><script>alert(1)</script>"), ""},
		{"a.svg", []byte(`<?xml version="1.0"?><!-- c --><!DOCTYPE svg><svg xmlns="http://www.w3.org/2000/svg"/>`), "image/svg+xml"},
		{"a.svg", []byte("\ufeff<svg>"), "image/svg+xml"},
		{"a.svg", []byte("<html><svg>"), ""},
		{"a.svg", []byte("<svgx>"), ""},
		// SVG без расширения .svg не принимается: отдан был бы как растр
		{"a.png", []byte("<svg>"), ""},
	}
	for _, tt := range tests {
		if got := SniffImage(tt.name, tt.head); got != tt.want {
			t.Errorf("SniffImage(%q, %q) = %q, want %q", tt.name, tt.head, got, tt.want)
		}
	}
}
