package company

import (
	"errors"
	"testing"

	"nexus/internal/domain/channel"
	"nexus/pkg/validation"
)

func TestValidINN(t *testing.T) {
	for _, inn := range []string{"7736207543", "7707083893", "500100732259"} {
		if !ValidINN(inn) {
			t.Errorf("ValidINN(%s) = false, want true", inn)
		}
	}
	for _, inn := range []string{"7736207544", "500100732258", "123", "77362075430", "773620754a"} {
		if ValidINN(inn) {
			t.Errorf("ValidINN(%s) = true, want false", inn)
		}
	}
}

func TestValidOGRN(t *testing.T) {
	for _, ogrn := range []string{"1027700229193", "1027700132195", "304500116000157"} {
		if !ValidOGRN(ogrn) {
			t.Errorf("ValidOGRN(%s) = false, want true", ogrn)
		}
	}
	for _, ogrn := range []string{"1027700229194", "304500116000158", "12345"} {
		if ValidOGRN(ogrn) {
			t.Errorf("ValidOGRN(%s) = true, want false", ogrn)
		}
	}
}

func paths(t *testing.T, err error) []string {
	t.Helper()
	var fe validation.Errors
	if !errors.As(err, &fe) {
		t.Fatalf("want validation errors, got %v", err)
	}
	var out []string
	for _, f := range fe {
		out = append(out, f.Path)
	}
	return out
}

func TestFields(t *testing.T) {
	f := Fields{
		Name:    "  Яндекс ",
		Website: "yandex.ru",
		Phones:  []channel.Channel{{Label: "офис", Value: "+7 495 739-70-00"}, {Value: " "}},
		Requisites: Requisites{
			INN: "7736 207 543", OGRN: "1027700229193", KPP: "770401001",
			BIK: "044525225", Account: "4070 2810 1000 0000 0001",
		},
	}
	f.Normalize()
	if f.Name != "Яндекс" || f.Website != "https://yandex.ru" || len(f.Phones) != 1 {
		t.Fatalf("normalized = %+v", f)
	}
	if f.Requisites.INN != "7736207543" || f.Requisites.Account != "40702810100000000001" {
		t.Fatalf("requisites = %+v", f.Requisites)
	}
	if err := f.Validate(); err != nil {
		t.Fatalf("Validate() = %v", err)
	}

	bad := Fields{
		Name:       "",
		Website:    "javascript:alert(1)",
		Relation:   "friend",
		Requisites: Requisites{INN: "7736207544", KPP: "77040100", Account: "123"},
	}
	bad.Normalize()
	got := paths(t, bad.Validate())
	want := []string{"name", "website", "relation", "requisites.inn", "requisites.kpp", "requisites.account"}
	if len(got) != len(want) {
		t.Fatalf("errors on %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("errors on %v, want %v", got, want)
		}
	}
}

func TestInteractionFields(t *testing.T) {
	ok := InteractionFields{HappenedOn: "2026-10-16", Kind: "call", Text: "Обсудили цены"}
	ok.Normalize()
	if err := ok.Validate(); err != nil {
		t.Fatalf("Validate() = %v", err)
	}
	bad := InteractionFields{HappenedOn: "16.10.2026", Kind: "fax", Text: "  "}
	bad.Normalize()
	if got := paths(t, bad.Validate()); len(got) != 3 {
		t.Fatalf("errors on %v, want text, happened_on, kind", got)
	}
}
