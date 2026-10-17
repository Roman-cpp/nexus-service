package handler

import (
	"encoding/json"
	"strings"
	"testing"

	"nexus/internal/domain/event"
)

func TestNullableStringStates(t *testing.T) {
	tests := []struct {
		body string
		want *string // nil — поле не меняется
	}{
		{`{}`, nil},
		{`{"start_time": null}`, ptrString("")},
		{`{"start_time": "18:30"}`, ptrString("18:30")},
	}

	for _, tt := range tests {
		var body eventUpdateBody
		if err := json.Unmarshal([]byte(tt.body), &body); err != nil {
			t.Fatalf("%s: %v", tt.body, err)
		}
		got := body.StartTime.clearable()
		switch {
		case tt.want == nil && got != nil:
			t.Errorf("%s: got %q, want untouched", tt.body, *got)
		case tt.want != nil && (got == nil || *got != *tt.want):
			t.Errorf("%s: got %v, want %q", tt.body, got, *tt.want)
		}
	}
}

// В списке заметки нет — и в JSON не должно быть пустого "note": "".
func TestEventListItemHidesNote(t *testing.T) {
	b, err := json.Marshal(eventListItem{Event: &event.Event{Title: "x", Note: ""}})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), `"note"`) {
		t.Fatalf("list item must not contain note: %s", b)
	}
	if !strings.Contains(string(b), `"title":"x"`) {
		t.Fatalf("embedded fields lost: %s", b)
	}
}

func ptrString(s string) *string { return &s }
