package music

import (
	"reflect"
	"testing"
)

func TestCreateTrackNormalizeLinks(t *testing.T) {
	dto := CreateTrackDTO{
		Title: "  Song ",
		Links: []Link{
			{URL: " https://music.yandex.ru/track/1 ", Label: " Яндекс "},
			{URL: ""},
			{URL: "https://music.yandex.ru/track/1", Label: "повтор"},
			{URL: "https://youtu.be/x"},
		},
	}
	dto.Normalize()
	want := []Link{
		{URL: "https://music.yandex.ru/track/1", Label: "Яндекс"},
		{URL: "https://youtu.be/x"},
	}
	if dto.Title != "Song" || !reflect.DeepEqual(dto.Links, want) {
		t.Fatalf("got %q %+v", dto.Title, dto.Links)
	}
	if err := dto.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
}

func TestLinksValidation(t *testing.T) {
	dto := CreateTrackDTO{Title: "x", Links: []Link{{URL: "javascript:alert(1)"}}}
	dto.Normalize()
	if dto.Validate() == nil {
		t.Fatal("javascript: link accepted")
	}

	many := make([]Link, MaxLinks+1)
	for i := range many {
		many[i] = Link{URL: "https://example.com/" + string(rune('a'+i))}
	}
	dto = CreateTrackDTO{Title: "x", Links: many}
	dto.Normalize()
	if dto.Validate() == nil {
		t.Fatal("too many links accepted")
	}
}

func TestValidateOrder(t *testing.T) {
	a := TrackID("0b9d7c1e-2f3a-4b5c-8d6e-7f8091a2b3c4")
	b := TrackID("1c0e8d2f-3a4b-4c6d-9e7f-8091a2b3c4d5")
	if err := ValidateOrder([]TrackID{a, b}); err != nil {
		t.Fatalf("valid order rejected: %v", err)
	}
	if ValidateOrder([]TrackID{a, a}) == nil {
		t.Fatal("duplicate accepted")
	}
	if ValidateOrder([]TrackID{"nope"}) == nil {
		t.Fatal("non-uuid accepted")
	}
}
