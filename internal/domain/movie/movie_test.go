package movie

import (
	"reflect"
	"testing"
)

func TestCreateNormalize(t *testing.T) {
	dto := CreateDTO{
		Title: "  Сталкер ",
		Links: []Link{
			{URL: " https://www.kinopoisk.ru/film/43911/ ", Label: " Кинопоиск "},
			{URL: ""},
			{URL: "https://www.kinopoisk.ru/film/43911/", Label: "повтор"},
			{URL: "https://youtu.be/x"},
		},
	}
	dto.Normalize()
	want := []Link{
		{URL: "https://www.kinopoisk.ru/film/43911/", Label: "Кинопоиск"},
		{URL: "https://youtu.be/x"},
	}
	if dto.Title != "Сталкер" || !reflect.DeepEqual(dto.Links, want) {
		t.Fatalf("got %q %+v", dto.Title, dto.Links)
	}
	if dto.Status != StatusWant {
		t.Fatalf("default status = %q", dto.Status)
	}
	if err := dto.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
}

func TestCreateValidate(t *testing.T) {
	year := 1500
	cases := map[string]CreateDTO{
		"blank title":  {Title: "  "},
		"js link":      {Title: "x", Links: []Link{{URL: "javascript:alert(1)"}}},
		"bad status":   {Title: "x", Status: "maybe"},
		"year too old": {Title: "x", Year: &year},
	}
	for name, dto := range cases {
		dto.Normalize()
		if dto.Validate() == nil {
			t.Errorf("%s: accepted", name)
		}
	}

	many := make([]Link, MaxLinks+1)
	for i := range many {
		many[i] = Link{URL: "https://example.com/" + string(rune('a'+i))}
	}
	dto := CreateDTO{Title: "x", Links: many}
	dto.Normalize()
	if dto.Validate() == nil {
		t.Fatal("too many links accepted")
	}
}

func TestUpdateValidate(t *testing.T) {
	if (UpdateDTO{}).Validate() == nil {
		t.Fatal("empty update accepted")
	}
	clear := UpdateDTO{Year: Nullable[int]{Set: true}}
	if err := clear.Validate(); err != nil {
		t.Fatalf("clearing year rejected: %v", err)
	}
	old := 100
	if (UpdateDTO{Year: Nullable[int]{Set: true, Value: &old}}).Validate() == nil {
		t.Fatal("year 100 accepted")
	}
	bad := Status("maybe")
	if (UpdateDTO{Status: &bad}).Validate() == nil {
		t.Fatal("bad status accepted")
	}
}

func TestParseListFilter(t *testing.T) {
	f, err := ParseListFilter(" дюна ", "watched", "year")
	if err != nil || f.Query != "дюна" || f.Status == nil || *f.Status != StatusWatched || f.Sort != SortYear {
		t.Fatalf("got %+v, %v", f, err)
	}
	if _, err := ParseListFilter("", "nope", ""); err == nil {
		t.Fatal("bad status accepted")
	}
	if _, err := ParseListFilter("", "", "nope"); err == nil {
		t.Fatal("bad sort accepted")
	}
}
