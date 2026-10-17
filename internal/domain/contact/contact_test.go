package contact

import (
	"errors"
	"testing"
	"time"

	"nexus/pkg/validation"
)

func ptr[T any](v T) *T { return &v }

func errPaths(t *testing.T, err error) []string {
	t.Helper()
	var fields validation.Errors
	if !errors.As(err, &fields) {
		t.Fatalf("want validation errors, got %v", err)
	}
	var out []string
	for _, f := range fields {
		out = append(out, f.Path)
	}
	return out
}

func TestNormalize(t *testing.T) {
	f := Fields{
		FirstName:          "  Аня ",
		Phones:             []Channel{{Label: "мобильный", Value: " +7 999 123-45-67 "}, {Label: "рабочий", Value: "  "}},
		Tags:               []string{"Работа", " работа ", "Семья  Петровых", ""},
		Birthday:           ptr("  "),
		BirthdayRemindDays: ptr(1),
	}
	f.Normalize()

	if f.FirstName != "Аня" {
		t.Errorf("FirstName = %q", f.FirstName)
	}
	if len(f.Phones) != 1 || f.Phones[0].Value != "+7 999 123-45-67" {
		t.Errorf("Phones = %+v, want the empty row dropped", f.Phones)
	}
	if len(f.Tags) != 2 || f.Tags[0] != "Работа" || f.Tags[1] != "Семья Петровых" {
		t.Errorf("Tags = %q", f.Tags)
	}
	if f.Birthday != nil || f.BirthdayRemindDays != nil {
		t.Errorf("blank birthday must clear both birthday and reminder")
	}
	if f.TimeZone != "UTC" {
		t.Errorf("TimeZone = %q, want UTC by default", f.TimeZone)
	}
}

func TestValidate(t *testing.T) {
	ok := func() Fields {
		return Fields{FirstName: "Аня", TimeZone: "Europe/Moscow"}
	}
	tests := []struct {
		name   string
		modify func(*Fields)
		want   []string
	}{
		{"company only", func(f *Fields) { f.FirstName, f.Company = "", "ООО Ромашка" }, nil},
		{"birthday without year", func(f *Fields) { f.Birthday = ptr("--02-29") }, nil},
		{"no name at all", func(f *Fields) { f.FirstName = "" }, []string{"first_name"}},
		{"letters in phone", func(f *Fields) { f.Phones = []Channel{{Value: "+7 999"}, {Value: "звонить Пете"}} }, []string{"phones.1"}},
		{"bad email", func(f *Fields) { f.Emails = []Channel{{Value: "anya@"}} }, []string{"emails.0"}},
		{"email with name", func(f *Fields) { f.Emails = []Channel{{Value: "Аня <a@b.ru>"}} }, []string{"emails.0"}},
		{"unknown messenger", func(f *Fields) { f.Messengers = []Messenger{{Type: "icq", Value: "1"}} }, []string{"messengers.0"}},
		{"birthday in future", func(f *Fields) { f.Birthday = ptr("2999-01-01") }, []string{"birthday"}},
		{"bad birthday", func(f *Fields) { f.Birthday = ptr("2001-02-29") }, []string{"birthday"}},
		{"remind too far", func(f *Fields) { f.Birthday, f.BirthdayRemindDays = ptr("1990-05-01"), ptr(40) }, []string{"birthday_remind_days"}},
		{"bad zone", func(f *Fields) { f.TimeZone = "Mars/Base" }, []string{"time_zone"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := ok()
			tt.modify(&f)
			f.Normalize()
			err := f.Validate()
			if len(tt.want) == 0 {
				if err != nil {
					t.Fatalf("Validate() = %v", err)
				}
				return
			}
			got := errPaths(t, err)
			if len(got) != len(tt.want) || got[0] != tt.want[0] {
				t.Fatalf("errors on %v, want %v", got, tt.want)
			}
		})
	}
}

func TestNextBirthdayReminder(t *testing.T) {
	msk := "Europe/Moscow"
	tests := []struct {
		name     string
		birthday string
		days     int
		now      string
		want     string
	}{
		{"later this year, on the day", "1990-11-20", 0, "2026-10-16T12:00:00Z", "2026-11-20T06:00:00Z"},
		{"day before", "1990-11-20", 1, "2026-10-16T12:00:00Z", "2026-11-19T06:00:00Z"},
		{"already passed this year", "1990-03-01", 0, "2026-10-16T12:00:00Z", "2027-03-01T06:00:00Z"},
		{"today but after 09:00", "1990-10-16", 0, "2026-10-16T12:00:00Z", "2027-10-16T06:00:00Z"},
		{"today before 09:00", "1990-10-16", 0, "2026-10-16T05:00:00Z", "2026-10-16T06:00:00Z"},
		{"leap day in a common year", "--02-29", 0, "2026-10-16T12:00:00Z", "2027-02-28T06:00:00Z"},
		{"leap day in a leap year", "--02-29", 0, "2027-10-16T12:00:00Z", "2028-02-29T06:00:00Z"},
		{"remind across new year", "1990-01-02", 7, "2026-12-01T12:00:00Z", "2026-12-26T06:00:00Z"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := &Contact{Birthday: ptr(tt.birthday), BirthdayRemindDays: ptr(tt.days), TimeZone: msk}
			now, _ := time.Parse(time.RFC3339, tt.now)
			got, err := c.NextBirthdayReminder(now)
			if err != nil || got == nil {
				t.Fatalf("NextBirthdayReminder() = %v, %v", got, err)
			}
			if want, _ := time.Parse(time.RFC3339, tt.want); !got.Equal(want) {
				t.Errorf("got %s, want %s", got.Format(time.RFC3339), tt.want)
			}
		})
	}

	if got, _ := (&Contact{Birthday: ptr("1990-01-01"), TimeZone: msk}).NextBirthdayReminder(time.Now()); got != nil {
		t.Error("reminder off must give nil")
	}
}

func TestOccurrences(t *testing.T) {
	day := func(s string) time.Time { d, _ := time.Parse("2006-01-02", s); return d }
	c := &Contact{ID: "c1", FirstName: "Аня", LastName: "Петрова", Birthday: ptr("1996-01-03")}

	// сетка календаря через Новый год
	got := c.Occurrences(day("2026-12-28"), day("2027-02-07"))
	if len(got) != 1 || got[0].Date != "2027-01-03" || got[0].Turns == nil || *got[0].Turns != 31 {
		t.Fatalf("Occurrences = %+v", got)
	}
	if got[0].Name != "Аня Петрова" {
		t.Errorf("Name = %q", got[0].Name)
	}

	noYear := &Contact{Company: "ООО Ромашка", Birthday: ptr("--06-10")}
	if got := noYear.Occurrences(day("2026-06-01"), day("2026-06-30")); len(got) != 1 || got[0].Turns != nil {
		t.Fatalf("no-year birthday: %+v", got)
	}

	// до рождения праздника нет
	if got := c.Occurrences(day("1990-01-01"), day("1990-12-31")); len(got) != 0 {
		t.Errorf("before birth: %+v", got)
	}
}
