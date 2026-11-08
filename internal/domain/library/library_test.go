package library

import (
	"reflect"
	"testing"
)

func TestSetStatusFillsReadingDates(t *testing.T) {
	b := &Book{Summary: Summary{Status: StatusWant}}

	b.SetStatus(StatusReading, "2026-10-01")
	if b.StartedOn == nil || *b.StartedOn != "2026-10-01" {
		t.Fatalf("started_on = %v, want 2026-10-01", b.StartedOn)
	}

	b.SetStatus(StatusDone, "2026-10-20")
	if b.FinishedOn == nil || *b.FinishedOn != "2026-10-20" {
		t.Fatalf("finished_on = %v, want 2026-10-20", b.FinishedOn)
	}

	// повторное «Читаю» и «Прочитано» заданные даты не сдвигают
	b.SetStatus(StatusReading, "2026-11-01")
	b.SetStatus(StatusDone, "2026-11-02")
	if *b.StartedOn != "2026-10-01" || *b.FinishedOn != "2026-10-20" {
		t.Fatalf("dates moved: started %s, finished %s", *b.StartedOn, *b.FinishedOn)
	}
}

func TestCreateBookNormalize(t *testing.T) {
	dto := CreateBookDTO{
		Title:    "  Война и мир \x07",
		Authors:  []string{" Лев Толстой ", "", "лев толстой", "Редактор"},
		ShelfIDs: []ShelfID{"a", "a", "b"},
	}
	dto.Normalize()

	if dto.Title != "Война и мир" {
		t.Errorf("title = %q", dto.Title)
	}
	if want := []string{"Лев Толстой", "Редактор"}; !reflect.DeepEqual(dto.Authors, want) {
		t.Errorf("authors = %q, want %q", dto.Authors, want)
	}
	if want := []ShelfID{"a", "b"}; !reflect.DeepEqual(dto.ShelfIDs, want) {
		t.Errorf("shelf_ids = %q, want %q", dto.ShelfIDs, want)
	}
	if dto.Status == nil || *dto.Status != StatusWant {
		t.Errorf("status = %v, want want", dto.Status)
	}
}

func TestUpdateBookValidate(t *testing.T) {
	if err := (UpdateBookDTO{}).Validate(); err == nil {
		t.Error("пустой PATCH должен быть ошибкой")
	}
	bad := 9
	if err := (UpdateBookDTO{Rating: Nullable[int]{Set: true, Value: &bad}}).Validate(); err == nil {
		t.Error("оценка 9 должна быть ошибкой")
	}
	// null — очистить оценку, это не ошибка
	if err := (UpdateBookDTO{Rating: Nullable[int]{Set: true}}).Validate(); err != nil {
		t.Errorf("очистка оценки: %v", err)
	}
	empty := ""
	if err := (UpdateBookDTO{URL: &empty}).Validate(); err != nil {
		t.Errorf("пустая ссылка — снять ссылку: %v", err)
	}
}
