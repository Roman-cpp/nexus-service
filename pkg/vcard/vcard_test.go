package vcard

import (
	"bytes"
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestRoundTrip(t *testing.T) {
	long := strings.Repeat("Очень длинная заметка, ", 10)
	card := Card{}
	card.Add(Property{Name: "FN", Value: Escape("Иван; Петров")})
	card.Add(Property{Name: "NOTE", Value: Escape(long + "\nвторая строка")})
	card.Add(Property{
		Group:  "item1",
		Name:   "TEL",
		Params: map[string][]string{"TYPE": {"cell", "voice"}, "X-LABEL": {"а: б"}},
		Value:  "+7 999 123-45-67",
	})

	var buf bytes.Buffer
	if err := Write(&buf, []Card{card}); err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(strings.TrimSuffix(buf.String(), "\r\n"), "\r\n") {
		if len(line) > lineLimit {
			t.Errorf("строка длиннее %d октетов: %q", lineLimit, line)
		}
	}

	cards, err := Parse(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if len(cards) != 1 {
		t.Fatalf("карточек: %d", len(cards))
	}
	got := cards[0]
	if fn, _ := got.First("fn"); Text(fn.Value) != "Иван; Петров" {
		t.Errorf("FN = %q", Text(fn.Value))
	}
	if note, _ := got.First("NOTE"); Text(note.Value) != long+"\nвторая строка" {
		t.Errorf("NOTE разошелся после переноса строк: %q", Text(note.Value))
	}
	tel, _ := got.First("TEL")
	if tel.Group != "item1" || !tel.HasType("CELL") || tel.Param("x-label") != "а: б" {
		t.Errorf("TEL = %+v", tel)
	}
}

func TestComponents(t *testing.T) {
	got := Components(`Петров;Иван\; мл.;;;`, ';')
	want := []string{"Петров", "Иван; мл.", "", "", ""}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Components = %q", got)
	}
	if Join(want, ';') != `Петров;Иван\; мл.;;;` {
		t.Errorf("Join = %q", Join(want, ';'))
	}
}

// Так выгружают контакты старые Android: 2.1, параметры без имени,
// кириллица в quoted-printable с мягкими переносами.
func TestParseLegacy(t *testing.T) {
	src := "BEGIN:VCARD\r\n" +
		"VERSION:2.1\r\n" +
		"N;CHARSET=UTF-8;ENCODING=QUOTED-PRINTABLE:=D0=9F=D0=B5=D1=82=D1=80=D0=BE=D0=B2;=D0=98=\r\n" +
		"=D0=B2=D0=B0=D0=BD;;;\r\n" +
		"TEL;CELL;PREF:+79991234567\r\n" +
		"END:VCARD\r\n"
	cards, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	n, _ := cards[0].First("N")
	if got := Components(n.Value, ';'); got[0] != "Петров" || got[1] != "Иван" {
		t.Errorf("N = %q", got)
	}
	tel, _ := cards[0].First("TEL")
	if !tel.HasType("cell") || !tel.HasType("pref") {
		t.Errorf("TEL params = %v", tel.Params)
	}
}

func TestParseErrors(t *testing.T) {
	for name, src := range map[string]string{
		"не закрыта":    "BEGIN:VCARD\nFN:a\n",
		"нет двоеточия": "BEGIN:VCARD\nFN\nEND:VCARD\n",
		"лишний END":    "END:VCARD\n",
	} {
		if _, err := Parse(strings.NewReader(src)); !errors.Is(err, ErrMalformed) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}

func TestParseSkipsNoise(t *testing.T) {
	src := "\uFEFFмусор до карточки\nBEGIN:VCARD\nFN:a\nEND:VCARD\n\nBEGIN:vcard\nfn:b\nend:vcard\n"
	cards, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	if len(cards) != 2 {
		t.Fatalf("карточек: %d", len(cards))
	}
}
