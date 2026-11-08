package project

import (
	"reflect"
	"testing"
)

func slots(pairs ...any) []Slot[string] {
	out := make([]Slot[string], 0, len(pairs)/2)
	for i := 0; i < len(pairs); i += 2 {
		out = append(out, Slot[string]{ID: pairs[i].(string), Position: pairs[i+1].(int)})
	}
	return out
}

func strPtr(s string) *string { return &s }

func TestPlace(t *testing.T) {
	tests := []struct {
		name     string
		siblings []Slot[string]
		moved    string
		after    *string
		want     Placement[string]
	}{
		{"пустой список", nil, "x", nil, Placement[string]{Position: 1024}},
		{"в начало", slots("a", 1024, "b", 2048), "x", nil, Placement[string]{Position: 512}},
		{"между соседями", slots("a", 1024, "b", 2048), "x", strPtr("a"), Placement[string]{Position: 1536}},
		{"в конец", slots("a", 1024, "b", 2048), "x", strPtr("b"), Placement[string]{Position: 3072}},
		{"сам себя не считает", slots("a", 1024, "x", 2048, "b", 3072), "x", strPtr("b"), Placement[string]{Position: 4096}},
		{
			"нет места между соседями — перенумерация",
			slots("a", 10, "b", 11), "x", strPtr("a"),
			Placement[string]{Position: 2048, Renumber: slots("a", 1024, "x", 2048, "b", 3072)},
		},
		{
			"нет места в начале — перенумерация",
			slots("a", 1, "b", 2), "x", nil,
			Placement[string]{Position: 1024, Renumber: slots("x", 1024, "a", 2048, "b", 3072)},
		},
		{
			"перенумерация при перестановке внутри списка",
			slots("a", 5, "b", 6, "x", 7), "x", strPtr("a"),
			Placement[string]{Position: 2048, Renumber: slots("a", 1024, "x", 2048, "b", 3072)},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Place(tt.siblings, tt.moved, tt.after)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestPlaceUnknownAfter(t *testing.T) {
	if _, err := Place(slots("a", 1024), "x", strPtr("missing")); err == nil {
		t.Fatal("want error for unknown after_id")
	}
	// после самого себя встать нельзя: его нет среди соседей
	if _, err := Place(slots("a", 1024, "x", 2048), "x", strPtr("x")); err == nil {
		t.Fatal("want error for after_id == moved")
	}
}
