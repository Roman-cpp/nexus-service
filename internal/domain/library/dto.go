package library

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"
	"unicode/utf8"

	"nexus/internal/domain/calendar"
	"nexus/pkg/validation"
)

// Nullable поле PATCH, которое можно не только задать, но и очистить: год,
// оценка, даты чтения. Set false — поле не передано; Set true и Value nil —
// очистить.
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

type CreateBookDTO struct {
	Title       string   `field:"title" validate:"required,notblank,max=300" msg:"required=Название обязательно;notblank=Название обязательно"`
	Authors     []string `field:"authors" validate:"-"`
	Year        *int     `field:"year" validate:"omitnil,min=0,max=3000"`
	Description string   `field:"description" validate:"max=5000"`
	URL         string   `field:"url" validate:"omitempty,max=2000,http_url"`
	// nil — не передано; Normalize подставит «Хочу прочитать»
	Status     *Status   `field:"status" validate:"required,oneof=want reading done dropped"`
	Rating     *int      `field:"rating" validate:"omitnil,min=1,max=5"`
	StartedOn  *string   `field:"started_on" validate:"-"`
	FinishedOn *string   `field:"finished_on" validate:"-"`
	Note       string    `field:"note" validate:"max=100000"`
	ShelfIDs   []ShelfID `field:"shelf_ids" validate:"-"`
}

// UpdateBookDTO частичное обновление: nil и Set false — поле не меняется.
type UpdateBookDTO struct {
	Title       *string    `field:"title" validate:"omitnil,notblank,max=300" msg:"notblank=Название обязательно"`
	Authors     *[]string  `field:"authors" validate:"-"`
	Description *string    `field:"description" validate:"omitnil,max=5000"`
	URL         *string    `field:"url" validate:"omitnil,max=2000"`
	Status      *Status    `field:"status" validate:"omitnil,oneof=want reading done dropped"`
	Note        *string    `field:"note" validate:"omitnil,max=100000"`
	ShelfIDs    *[]ShelfID `field:"shelf_ids" validate:"-"`
	// проверяются в Validate: тегами Nullable не описать
	Year       Nullable[int]    `validate:"-"`
	Rating     Nullable[int]    `validate:"-"`
	StartedOn  Nullable[string] `validate:"-"`
	FinishedOn Nullable[string] `validate:"-"`
}

type CreateShelfDTO struct {
	Name  string `field:"name" validate:"required,notblank,max=100" msg:"required=Название обязательно;notblank=Название обязательно"`
	Color *Color `field:"color" validate:"required,oneof=gray blue green yellow orange red purple"`
}

type UpdateShelfDTO struct {
	Name  *string `field:"name" validate:"omitnil,notblank,max=100" msg:"notblank=Название обязательно"`
	Color *Color  `field:"color" validate:"omitnil,oneof=gray blue green yellow orange red purple"`
}

type CreateMarkDTO struct {
	Page  int    `field:"page" validate:"min=1" msg:"min=Номер страницы — целое число от 1"`
	Label string `field:"label" validate:"max=200"`
}

type UpdateMarkDTO struct {
	Label *string `field:"label" validate:"omitnil,max=200"`
}

// ProgressDTO — где остановился в читалке. Today — день пользователя: им
// помечается начало чтения, если книга была в «Хочу прочитать».
type ProgressDTO struct {
	Page  int    `field:"page" validate:"min=1" msg:"min=Номер страницы — целое число от 1"`
	Today string `validate:"-"`
}

// Sort порядок книг в списке.
type Sort string

const (
	SortUpdated  Sort = "updated"
	SortTitle    Sort = "title"
	SortLastRead Sort = "last_read"
	SortAdded    Sort = "added"
)

// ListFilter пустые поля — без фильтра.
type ListFilter struct {
	Status  *Status
	ShelfID *ShelfID
	Query   string
	Sort    Sort
}

// ParseListFilter разбирает query-параметры списка.
func ParseListFilter(status, shelf, q, sort string) (ListFilter, error) {
	f := ListFilter{Query: strings.TrimSpace(validation.StripControl(q)), Sort: SortUpdated}
	if status != "" {
		if err := validation.Var(status, "status", statusRule); err != nil {
			return f, err
		}
		s := Status(status)
		f.Status = &s
	}
	if shelf != "" {
		if err := validation.Var(shelf, "shelf", "uuid"); err != nil {
			return f, err
		}
		id := ShelfID(shelf)
		f.ShelfID = &id
	}
	if sort != "" {
		if err := validation.Var(sort, "sort", sortRule); err != nil {
			return f, err
		}
		f.Sort = Sort(sort)
	}
	if utf8.RuneCountInString(f.Query) > 200 {
		return f, validation.New("q", "Слишком длинный запрос")
	}
	return f, nil
}

// ParseDay проверяет день YYYY-MM-DD — для «сегодня» в query.
func ParseDay(path, raw string) (string, error) {
	d, err := calendar.ParseDate(path, raw)
	return string(d), err
}

func (dto *CreateBookDTO) Normalize() {
	dto.Title = normalizeLine(dto.Title)
	dto.Authors = normalizeAuthors(dto.Authors)
	dto.Description = normalizeText(dto.Description)
	dto.URL = strings.TrimSpace(dto.URL)
	dto.Note = normalizeText(dto.Note)
	dto.StartedOn = mapPtr(dto.StartedOn, strings.TrimSpace)
	dto.FinishedOn = mapPtr(dto.FinishedOn, strings.TrimSpace)
	dto.ShelfIDs = uniqueShelves(dto.ShelfIDs)
	if dto.Status == nil {
		s := StatusWant
		dto.Status = &s
	}
}

func (dto CreateBookDTO) Validate() error {
	var errs validation.Errors
	errs = appendErr(errs, validation.Struct(dto))
	errs = append(errs, authorsErrors(dto.Authors)...)
	errs = append(errs, dayErrors("started_on", dto.StartedOn)...)
	errs = append(errs, dayErrors("finished_on", dto.FinishedOn)...)
	errs = append(errs, shelfIDErrors(dto.ShelfIDs)...)
	if len(errs) > 0 {
		return errs
	}
	return nil
}

func (dto *UpdateBookDTO) Normalize() {
	dto.Title = mapPtr(dto.Title, normalizeLine)
	if dto.Authors != nil {
		a := normalizeAuthors(*dto.Authors)
		dto.Authors = &a
	}
	dto.Description = mapPtr(dto.Description, normalizeText)
	dto.URL = mapPtr(dto.URL, strings.TrimSpace)
	dto.Note = mapPtr(dto.Note, normalizeText)
	dto.StartedOn.Value = mapPtr(dto.StartedOn.Value, strings.TrimSpace)
	dto.FinishedOn.Value = mapPtr(dto.FinishedOn.Value, strings.TrimSpace)
	if dto.ShelfIDs != nil {
		s := uniqueShelves(*dto.ShelfIDs)
		dto.ShelfIDs = &s
	}
}

func (dto UpdateBookDTO) Validate() error {
	if dto.Title == nil && dto.Authors == nil && dto.Description == nil && dto.URL == nil &&
		dto.Status == nil && dto.Note == nil && dto.ShelfIDs == nil &&
		!dto.Year.Set && !dto.Rating.Set && !dto.StartedOn.Set && !dto.FinishedOn.Set {
		return validation.New("body", "Нужно передать хотя бы одно поле книги")
	}
	var errs validation.Errors
	errs = appendErr(errs, validation.Struct(dto))
	if dto.URL != nil && *dto.URL != "" {
		errs = appendErr(errs, validation.Var(*dto.URL, "url", "http_url"))
	}
	if dto.Authors != nil {
		errs = append(errs, authorsErrors(*dto.Authors)...)
	}
	if dto.Year.Value != nil {
		errs = appendErr(errs, validation.Var(*dto.Year.Value, "year", "min=0,max=3000"))
	}
	if dto.Rating.Value != nil {
		errs = appendErr(errs, validation.Var(*dto.Rating.Value, "rating", "min=1,max=5"))
	}
	errs = append(errs, dayErrors("started_on", dto.StartedOn.Value)...)
	errs = append(errs, dayErrors("finished_on", dto.FinishedOn.Value)...)
	if dto.ShelfIDs != nil {
		errs = append(errs, shelfIDErrors(*dto.ShelfIDs)...)
	}
	if len(errs) > 0 {
		return errs
	}
	return nil
}

func (dto *CreateShelfDTO) Normalize() {
	dto.Name = normalizeLine(dto.Name)
	if dto.Color == nil {
		c := DefaultColor
		dto.Color = &c
	}
}

func (dto CreateShelfDTO) Validate() error { return validation.Struct(dto) }

func (dto *UpdateShelfDTO) Normalize() { dto.Name = mapPtr(dto.Name, normalizeLine) }

func (dto UpdateShelfDTO) Validate() error {
	if dto.Name == nil && dto.Color == nil {
		return validation.New("body", "Нужно передать хотя бы одно поле: name, color")
	}
	return validation.Struct(dto)
}

func (dto *CreateMarkDTO) Normalize() { dto.Label = normalizeLine(dto.Label) }

func (dto CreateMarkDTO) Validate() error { return validation.Struct(dto) }

func (dto *UpdateMarkDTO) Normalize() { dto.Label = mapPtr(dto.Label, normalizeLine) }

func (dto UpdateMarkDTO) Validate() error {
	if dto.Label == nil {
		return validation.New("body", "Нужно передать поле label")
	}
	return validation.Struct(dto)
}

func (dto ProgressDTO) Validate() error { return validation.Struct(dto) }

// normalizeAuthors убирает пустые строки и повторы, порядок сохраняет: он
// как на обложке.
func normalizeAuthors(in []string) []string {
	out := make([]string, 0, len(in))
	seen := make(map[string]bool, len(in))
	for _, a := range in {
		a = normalizeLine(a)
		key := strings.ToLower(a)
		if a == "" || seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, a)
	}
	return out
}

func authorsErrors(authors []string) validation.Errors {
	if len(authors) > MaxAuthors {
		return validation.New("authors", "Не больше "+strconv.Itoa(MaxAuthors)+" авторов")
	}
	for _, a := range authors {
		if utf8.RuneCountInString(a) > MaxAuthorLen {
			return validation.New("authors", "Имя автора — не длиннее "+strconv.Itoa(MaxAuthorLen)+" символов")
		}
	}
	return nil
}

func uniqueShelves(in []ShelfID) []ShelfID {
	out := make([]ShelfID, 0, len(in))
	seen := make(map[ShelfID]bool, len(in))
	for _, id := range in {
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

func shelfIDErrors(ids []ShelfID) validation.Errors {
	for _, id := range ids {
		if err := validation.Var(string(id), "shelf_ids", "uuid"); err != nil {
			return validation.New("shelf_ids", "Некорректный идентификатор полки")
		}
	}
	return nil
}

// dayErrors проверяет дату: nil — ее нет, это не ошибка.
func dayErrors(path string, day *string) validation.Errors {
	if day == nil {
		return nil
	}
	if _, err := calendar.ParseDate(path, *day); err != nil {
		if fe, ok := err.(validation.Errors); ok {
			return fe
		}
		return validation.New(path, "Некорректная дата")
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

// normalizeText — для текстов в Markdown: переводы строк и табы остаются.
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
