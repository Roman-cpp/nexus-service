package event

import (
	"testing"
	"time"
)

func TestSchedule(t *testing.T) {
	tests := []struct {
		name      string
		dto       CreateDTO
		wantFires map[int]string // offset → момент в UTC, RFC3339
	}{
		{
			name: "timed event in Moscow",
			dto: CreateDTO{Title: "x", StartsOn: "2026-11-20", StartTime: "19:00", TimeZone: "Europe/Moscow",
				Reminders: []int{60, 1440}},
			wantFires: map[int]string{60: "2026-11-20T15:00:00Z", 1440: "2026-11-19T16:00:00Z"},
		},
		{
			name: "all-day counts from 09:00",
			dto: CreateDTO{Title: "x", StartsOn: "2026-11-20", TimeZone: "Europe/Moscow",
				Reminders: []int{0, 1440}},
			wantFires: map[int]string{0: "2026-11-20T06:00:00Z", 1440: "2026-11-19T06:00:00Z"},
		},
		{
			// 29 марта 2026 Берлин переходит на летнее время: за день до
			// 10:00 по стенным часам — это 23 часа назад, а не 24
			name: "across DST change",
			dto: CreateDTO{Title: "x", StartsOn: "2026-03-29", StartTime: "10:00", TimeZone: "Europe/Berlin",
				Reminders: []int{1440}},
			wantFires: map[int]string{1440: "2026-03-28T08:00:00Z"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.dto.Normalize()
			e := NewEvent("owner", tt.dto)
			if err := e.Validate(); err != nil {
				t.Fatalf("Validate() = %v", err)
			}
			schedule, err := e.Schedule()
			if err != nil {
				t.Fatal(err)
			}
			if len(schedule) != len(tt.wantFires) {
				t.Fatalf("got %d reminders, want %d", len(schedule), len(tt.wantFires))
			}
			for _, r := range schedule {
				want, _ := time.Parse(time.RFC3339, tt.wantFires[r.OffsetMinutes])
				if !r.FireAt.Equal(want) {
					t.Errorf("offset %d fires at %s, want %s", r.OffsetMinutes, r.FireAt.Format(time.RFC3339), want.Format(time.RFC3339))
				}
			}
		})
	}
}

func TestRemindersNormalizedAndValidated(t *testing.T) {
	dto := validCreate()
	dto.Reminders = []int{60, 15, 60}
	e := NewEvent("owner", dto)
	if got := e.Reminders; len(got) != 2 || got[0] != 15 || got[1] != 60 {
		t.Fatalf("Reminders = %v, want [15 60]", got)
	}

	if NewEvent("owner", validCreate()).Reminders == nil {
		t.Error("no reminders must be an empty slice, not nil (JSON [] vs null)")
	}

	for name, offsets := range map[string][]int{
		"negative": {-5},
		"too far":  {MaxReminderOffset + 1},
		"too many": {0, 5, 10, 15, 30, 60},
	} {
		d := validCreate()
		d.Reminders = offsets
		if got := paths(t, NewEvent("owner", d).Validate()); len(got) != 1 || got[0] != "reminders" {
			t.Errorf("%s: errors on %v, want [reminders]", name, got)
		}
	}
}
