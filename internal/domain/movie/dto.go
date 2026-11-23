package movie

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"
	"unicode/utf8"

	"nexus/pkg/validation"
)

// Nullable поле PATCH, которое можно не только задать, но и очистить (год).
// Set false — поле не передано; Set true и Value nil — очистить.
type Nullable[T any] struct {
	Set   bool
	Value *T
}

// UnmarshalJSON вызывается только для присутствующего ключа — отсюда Set.
func (n *Nullable[T]) UnmarshalJSON(b []byte) error {
	n.Set = true
	if bytes.Equal(b, []byte("null")) {
		n.Value = nil
		return nil
	}
	return json.Unmarshal(b, &n.Value)
}

type CreateDTO struct {
	Title       string `field:"title" validate:"required,notblank,max=300" msg:"required=Название обязательно;notblank=Название обязательно"`
	Year        *int   `field:"year" validate:"omitnil,min=1800,max=3000" msg:"min=Год от 1800 до 3000;max=Год от 1800 до 3000"`
	Description string `field:"description" validate:"max=20000"`
	Links       []Link `field:"links" validate:"-"`
	Status      Status `field:"status" validate:"oneof=want watched"`
}

// UpdateDTO частичное обновление: nil и Set false — поле не меняется.
type UpdateDTO struct {
	Title       *string `field:"title" validate:"omitnil,notblank,max=300" msg:"notblank=Название обязательно"`
	Description *string `field:"description" validate:"omitnil,max=20000"`
	Links       *[]Link `field:"links" validate:"-"`
	Status      *Status `field:"status" validate:"omitnil,oneof=want watched"`
	// проверяется в Validate: тегами Nullable не описать
	Year Nullable[int] `validate:"-"`
}

// Sort порядок фильмов в списке.
type Sort string

const (
	SortUpdated Sort = "updated"
	SortAdded   Sort = "added"
	SortTitle   Sort = "title"
	SortYear    Sort = "year"
)

// ListFilter пустые поля — без фильтра.
type ListFilter struct {
	Query  string
	Status *Status
	Sort   Sort
}

// ParseListFilter разбирает query-параметры списка.
func ParseListFilter(q, status, sort string) (ListFilter, error) {
	f := ListFilter{Query: normalizeLine(q), Sort: SortUpdated}
	if utf8.RuneCountInString(f.Query) > 200 {
		return f, validation.New("q", "Слишком длинный запрос")
	}
	if status != "" {
		if err := validation.Var(status, "status", statusRule); err != nil {
			return f, err
		}
		st := Status(status)
		f.Status = &st
	}
	if sort != "" {
		if err := validation.Var(sort, "sort", sortRule); err != nil {
			return f, err
		}
		f.Sort = Sort(sort)
	}
	return f, nil
}

func (dto *CreateDTO) Normalize() {
	dto.Title = normalizeLine(dto.Title)
	dto.Description = normalizeText(dto.Description)
	dto.Links = normalizeLinks(dto.Links)
	if dto.Status == "" {
		dto.Status = StatusWant
	}
}

func (dto CreateDTO) Validate() error {
	var errs validation.Errors
	errs = appendErr(errs, validation.Struct(dto))
	errs = append(errs, linksErrors(dto.Links)...)
	if len(errs) > 0 {
		return errs
	}
	return nil
}

func (dto *UpdateDTO) Normalize() {
	dto.Title = mapPtr(dto.Title, normalizeLine)
	dto.Description = mapPtr(dto.Description, normalizeText)
	dto.Links = mapPtr(dto.Links, normalizeLinks)
}

func (dto UpdateDTO) Validate() error {
	if dto.Title == nil && dto.Description == nil && dto.Links == nil && dto.Status == nil && !dto.Year.Set {
		return validation.New("body", "Нужно передать хотя бы одно поле фильма")
	}
	var errs validation.Errors
	errs = appendErr(errs, validation.Struct(dto))
	if dto.Links != nil {
		errs = append(errs, linksErrors(*dto.Links)...)
	}
	if v := dto.Year.Value; v != nil && (*v < MinYear || *v > MaxYear) {
		errs = append(errs, validation.New("year", "Год от 1800 до 3000")...)
	}
	if len(errs) > 0 {
		return errs
	}
	return nil
}

// normalizeLinks убирает пустые строки и повторы адресов, порядок
// сохраняет: первая ссылка — главная кнопка «Смотреть».
func normalizeLinks(in []Link) []Link {
	out := make([]Link, 0, len(in))
	seen := make(map[string]bool, len(in))
	for _, l := range in {
		l.URL = strings.TrimSpace(l.URL)
		l.Label = normalizeLine(l.Label)
		if l.URL == "" || seen[l.URL] {
			continue
		}
		seen[l.URL] = true
		out = append(out, l)
	}
	return out
}

func linksErrors(links []Link) validation.Errors {
	if len(links) > MaxLinks {
		return validation.New("links", "Не больше "+strconv.Itoa(MaxLinks)+" ссылок")
	}
	for i, l := range links {
		path := "links." + strconv.Itoa(i)
		if utf8.RuneCountInString(l.URL) > MaxURL {
			return validation.New(path+".url", "Ссылка длиннее "+strconv.Itoa(MaxURL)+" символов")
		}
		if err := validation.Var(l.URL, path+".url", "http_url"); err != nil {
			return validation.New(path+".url", "Ожидается ссылка http или https")
		}
		if utf8.RuneCountInString(l.Label) > MaxLinkLabel {
			return validation.New(path+".label", "Подпись — не длиннее "+strconv.Itoa(MaxLinkLabel)+" символов")
		}
	}
	return nil
}

func appendErr(errs validation.Errors, err error) validation.Errors {
	if err == nil {
		return errs
	}
	if fe, ok := err.(validation.Errors); ok {
		return append(errs, fe...)
	}
	return append(errs, validation.New("body", err.Error())...)
}

// normalizeLine — для названий: без управляющих символов и пробелов по краям.
func normalizeLine(s string) string {
	return strings.TrimSpace(validation.StripControl(s))
}

// normalizeText — для описания: переводы строк и табы остаются.
func normalizeText(s string) string {
	return strings.TrimSpace(validation.StripControl(s))
}

func mapPtr[T any](p *T, fn func(T) T) *T {
	if p == nil {
		return nil
	}
	v := fn(*p)
	return &v
}
