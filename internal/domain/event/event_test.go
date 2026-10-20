package event

import (
	"errors"
	"testing"

	"nexus/pkg/validation"
)

func ptr(s string) *string { return &s }

func validCreate() CreateDTO {
	return CreateDTO{
		Title:    "Конференция",
		StartsOn: "2026-11-03",
		TimeZone: "Europe/Moscow",
	}
}

// paths возвращает поля, на которые пожаловалась валидация.
func paths(t *testing.T, err error) []string {
	t.Helper()
	var fields validation.Errors
	if !errors.As(err, &fields) {
		t.Fatalf("want validation.Errors, got %v", err)
	}
	out := make([]string, 0, len(fields))
	for _, f := range fields {
		out = append(out, f.Path)
	}
	return out
}

func TestNewEventDefaults(t *testing.T) {
	e := NewEvent("owner", validCreate())

	if e.EndsOn != e.StartsOn {
		t.Errorf("EndsOn = %q, want same as StartsOn", e.EndsOn)
	}
	if e.Status != StatusPlanned {
		t.Errorf("Status = %q, want planned", e.Status)
	}
	if e.StartTime != nil || e.EndTime != nil {
		t.Errorf("all-day event must have nil times")
	}
	if err := e.Validate(); err != nil {
		t.Fatalf("Validate() = %v", err)
	}
}

func TestValidate(t *testing.T) {
	tests := []struct {
		name   string
		modify func(*CreateDTO)
		want   []string // пусто — ошибок нет
	}{
		{"timed same day", func(d *CreateDTO) { d.StartTime, d.EndTime = "18:00", "21:30" }, nil},
		{"multi-day with times across midnight", func(d *CreateDTO) {
			d.EndsOn, d.StartTime, d.EndTime = "2026-11-04", "22:00", "02:00"
		}, nil},
		{"place url", func(d *CreateDTO) { d.PlaceURL = "https://yandex.ru/maps/?text=x" }, nil},
		{"blank title", func(d *CreateDTO) { d.Title = "" }, []string{"title"}},
		{"bad date", func(d *CreateDTO) { d.StartsOn = "2026-02-30" }, []string{"starts_on"}},
		{"ends before starts", func(d *CreateDTO) { d.EndsOn = "2026-11-02" }, []string{"ends_on"}},
		{"longest allowed", func(d *CreateDTO) { d.EndsOn = "2027-11-03" }, nil},
		{"too long", func(d *CreateDTO) { d.EndsOn = "2027-11-04" }, []string{"ends_on"}},
		{"bad time", func(d *CreateDTO) { d.StartTime = "24:00" }, []string{"start_time"}},
		{"end without start", func(d *CreateDTO) { d.EndTime = "10:00" }, []string{"end_time"}},
		{"end before start same day", func(d *CreateDTO) { d.StartTime, d.EndTime = "18:00", "18:00" }, []string{"end_time"}},
		{"unknown zone", func(d *CreateDTO) { d.TimeZone = "Mars/Olympus" }, []string{"time_zone"}},
		{"server local zone", func(d *CreateDTO) { d.TimeZone = "Local" }, []string{"time_zone"}},
		{"missing zone", func(d *CreateDTO) { d.TimeZone = "" }, []string{"time_zone"}},
		{"bad status", func(d *CreateDTO) { d.Status = "maybe" }, []string{"status"}},
		{"javascript url", func(d *CreateDTO) { d.PlaceURL = "javascript:alert(1)" }, []string{"place_url"}},
		{"all errors at once", func(d *CreateDTO) { d.Title, d.StartTime = "", "9:00" }, []string{"title", "start_time"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dto := validCreate()
			tt.modify(&dto)
			dto.Normalize()
			err := NewEvent("owner", dto).Validate()

			if len(tt.want) == 0 {
				if err != nil {
					t.Fatalf("Validate() = %v, want nil", err)
				}
				return
			}
			got := paths(t, err)
			if len(got) != len(tt.want) {
				t.Fatalf("errors on %v, want %v", got, tt.want)
			}
			for i := range got {
				if got[i] != tt.want[i] {
					t.Fatalf("errors on %v, want %v", got, tt.want)
				}
			}
		})
	}
}

func TestApply(t *testing.T) {
	dto := validCreate()
	dto.StartTime, dto.EndTime = "10:00", "12:00"
	e := NewEvent("owner", dto)

	// null в JSON приходит пустой строкой — время очищается, мероприятие
	// становится «на весь день»; не переданные поля не трогаются.
	update := UpdateDTO{StartTime: ptr(""), EndTime: ptr(""), Status: ptr("going")}
	update.Normalize()
	e.Apply(update)

	if e.StartTime != nil || e.EndTime != nil {
		t.Errorf("times not cleared: %v %v", e.StartTime, e.EndTime)
	}
	if e.Status != StatusGoing {
		t.Errorf("Status = %q", e.Status)
	}
	if e.Title != "Конференция" {
		t.Errorf("Title changed: %q", e.Title)
	}
	if err := e.Validate(); err != nil {
		t.Fatalf("Validate() = %v", err)
	}

	// Сдвиг начала за конец ловится на итоговом состоянии, хотя конец в
	// запросе не приходил.
	e.Apply(UpdateDTO{StartsOn: ptr("2026-12-01")})
	if got := paths(t, e.Validate()); len(got) != 1 || got[0] != "ends_on" {
		t.Fatalf("errors on %v, want [ends_on]", got)
	}
}

func TestUpdateIsEmpty(t *testing.T) {
	if !(UpdateDTO{}).IsEmpty() {
		t.Error("empty DTO must be empty")
	}
	if (UpdateDTO{Note: ptr("")}).IsEmpty() {
		t.Error("DTO with cleared note is not empty")
	}
}
