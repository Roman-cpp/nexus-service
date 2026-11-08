package music

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"
	"unicode/utf8"

	"nexus/pkg/validation"
)

// Nullable поле PATCH, которое можно не только задать, но и очистить: год,
// номер, длительность. Set false — поле не передано; Set true и Value nil —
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

type CreateTrackDTO struct {
	Title       string       `field:"title" validate:"required,notblank,max=300" msg:"required=Название обязательно;notblank=Название обязательно"`
	Artist      string       `field:"artist" validate:"max=300"`
	Album       string       `field:"album" validate:"max=300"`
	Year        *int         `field:"year" validate:"omitnil,min=0,max=3000"`
	TrackNo     *int         `field:"track_no" validate:"omitnil,min=1,max=10000"`
	DurationMs  *int         `field:"duration_ms" validate:"omitnil,min=0"`
	Links       []Link       `field:"links" validate:"-"`
	Lyrics      string       `field:"lyrics" validate:"max=50000"`
	Note        string       `field:"note" validate:"max=20000"`
	Favorite    bool         `field:"favorite" validate:"-"`
	PlaylistIDs []PlaylistID `field:"playlist_ids" validate:"-"`
}

// UpdateTrackDTO частичное обновление: nil и Set false — поле не меняется.
type UpdateTrackDTO struct {
	Title       *string       `field:"title" validate:"omitnil,notblank,max=300" msg:"notblank=Название обязательно"`
	Artist      *string       `field:"artist" validate:"omitnil,max=300"`
	Album       *string       `field:"album" validate:"omitnil,max=300"`
	Links       *[]Link       `field:"links" validate:"-"`
	Lyrics      *string       `field:"lyrics" validate:"omitnil,max=50000"`
	Note        *string       `field:"note" validate:"omitnil,max=20000"`
	Favorite    *bool         `field:"favorite" validate:"-"`
	PlaylistIDs *[]PlaylistID `field:"playlist_ids" validate:"-"`
	// проверяются в Validate: тегами Nullable не описать
	Year       Nullable[int] `validate:"-"`
	TrackNo    Nullable[int] `validate:"-"`
	DurationMs Nullable[int] `validate:"-"`
}

type CreatePlaylistDTO struct {
	Name        string `field:"name" validate:"required,notblank,max=100" msg:"required=Название обязательно;notblank=Название обязательно"`
	Description string `field:"description" validate:"max=1000"`
	Color       *Color `field:"color" validate:"required,oneof=gray blue green yellow orange red purple"`
}

type UpdatePlaylistDTO struct {
	Name        *string `field:"name" validate:"omitnil,notblank,max=100" msg:"notblank=Название обязательно"`
	Description *string `field:"description" validate:"omitnil,max=1000"`
	Color       *Color  `field:"color" validate:"omitnil,oneof=gray blue green yellow orange red purple"`
}

// AddTracksDTO треки в плейлист: Position nil — в конец, иначе с этого
// места (с нуля). Уже стоящие в плейлисте пропускаются.
type AddTracksDTO struct {
	TrackIDs []TrackID `field:"track_ids" validate:"-"`
	Position *int      `field:"position" validate:"omitnil,min=0"`
}

// Sort порядок треков в списке.
type Sort string

const (
	SortAdded  Sort = "added"
	SortTitle  Sort = "title"
	SortArtist Sort = "artist"
	SortPlayed Sort = "played"
)

// Has — у трека есть файл, ссылки или слова.
type Has string

const (
	HasFile   Has = "file"
	HasLink   Has = "link"
	HasLyrics Has = "lyrics"
)

// ListFilter пустые поля — без фильтра. Artist и Album — точное
// совпадение без учета регистра: их значения фронт берет из самих треков.
type ListFilter struct {
	Query    string
	Artist   *string
	Album    *string
	Favorite bool
	Has      *Has
	Sort     Sort
}

// ParseListFilter разбирает query-параметры списка.
func ParseListFilter(q, artist, album, favorite, has, sort string) (ListFilter, error) {
	f := ListFilter{Query: strings.TrimSpace(validation.StripControl(q)), Sort: SortAdded}
	if utf8.RuneCountInString(f.Query) > 200 {
		return f, validation.New("q", "Слишком длинный запрос")
	}
	if artist != "" {
		a := normalizeLine(artist)
		f.Artist = &a
	}
	if album != "" {
		a := normalizeLine(album)
		f.Album = &a
	}
	switch favorite {
	case "", "0", "false":
	case "1", "true":
		f.Favorite = true
	default:
		return f, validation.New("favorite", "Ожидается true или false")
	}
	if has != "" {
		if err := validation.Var(has, "has", hasRule); err != nil {
			return f, err
		}
		h := Has(has)
		f.Has = &h
	}
	if sort != "" {
		if err := validation.Var(sort, "sort", sortRule); err != nil {
			return f, err
		}
		f.Sort = Sort(sort)
	}
	return f, nil
}

func (dto *CreateTrackDTO) Normalize() {
	dto.Title = normalizeLine(dto.Title)
	dto.Artist = normalizeLine(dto.Artist)
	dto.Album = normalizeLine(dto.Album)
	dto.Links = normalizeLinks(dto.Links)
	dto.Lyrics = normalizeText(dto.Lyrics)
	dto.Note = normalizeText(dto.Note)
	dto.PlaylistIDs = unique(dto.PlaylistIDs)
}

func (dto CreateTrackDTO) Validate() error {
	var errs validation.Errors
	errs = appendErr(errs, validation.Struct(dto))
	errs = append(errs, linksErrors(dto.Links)...)
	errs = append(errs, uuidErrors("playlist_ids", dto.PlaylistIDs)...)
	if len(errs) > 0 {
		return errs
	}
	return nil
}

func (dto *UpdateTrackDTO) Normalize() {
	dto.Title = mapPtr(dto.Title, normalizeLine)
	dto.Artist = mapPtr(dto.Artist, normalizeLine)
	dto.Album = mapPtr(dto.Album, normalizeLine)
	dto.Links = mapPtr(dto.Links, normalizeLinks)
	dto.Lyrics = mapPtr(dto.Lyrics, normalizeText)
	dto.Note = mapPtr(dto.Note, normalizeText)
	dto.PlaylistIDs = mapPtr(dto.PlaylistIDs, unique[PlaylistID])
}

func (dto UpdateTrackDTO) Validate() error {
	if dto.Title == nil && dto.Artist == nil && dto.Album == nil && dto.Links == nil &&
		dto.Lyrics == nil && dto.Note == nil && dto.Favorite == nil && dto.PlaylistIDs == nil &&
		!dto.Year.Set && !dto.TrackNo.Set && !dto.DurationMs.Set {
		return validation.New("body", "Нужно передать хотя бы одно поле трека")
	}
	var errs validation.Errors
	errs = appendErr(errs, validation.Struct(dto))
	if dto.Links != nil {
		errs = append(errs, linksErrors(*dto.Links)...)
	}
	if dto.Year.Value != nil {
		errs = appendErr(errs, validation.Var(*dto.Year.Value, "year", "min=0,max=3000"))
	}
	if dto.TrackNo.Value != nil {
		errs = appendErr(errs, validation.Var(*dto.TrackNo.Value, "track_no", "min=1,max=10000"))
	}
	if dto.DurationMs.Value != nil {
		errs = appendErr(errs, validation.Var(*dto.DurationMs.Value, "duration_ms", "min=0"))
	}
	if dto.PlaylistIDs != nil {
		errs = append(errs, uuidErrors("playlist_ids", *dto.PlaylistIDs)...)
	}
	if len(errs) > 0 {
		return errs
	}
	return nil
}

func (dto *CreatePlaylistDTO) Normalize() {
	dto.Name = normalizeLine(dto.Name)
	dto.Description = normalizeText(dto.Description)
	if dto.Color == nil {
		c := DefaultColor
		dto.Color = &c
	}
}

func (dto CreatePlaylistDTO) Validate() error { return validation.Struct(dto) }

func (dto *UpdatePlaylistDTO) Normalize() {
	dto.Name = mapPtr(dto.Name, normalizeLine)
	dto.Description = mapPtr(dto.Description, normalizeText)
}

func (dto UpdatePlaylistDTO) Validate() error {
	if dto.Name == nil && dto.Description == nil && dto.Color == nil {
		return validation.New("body", "Нужно передать хотя бы одно поле: name, description, color")
	}
	return validation.Struct(dto)
}

func (dto *AddTracksDTO) Normalize() { dto.TrackIDs = unique(dto.TrackIDs) }

func (dto AddTracksDTO) Validate() error {
	if len(dto.TrackIDs) == 0 {
		return validation.New("track_ids", "Выберите хотя бы один трек")
	}
	var errs validation.Errors
	errs = appendErr(errs, validation.Struct(dto))
	errs = append(errs, uuidErrors("track_ids", dto.TrackIDs)...)
	if len(errs) > 0 {
		return errs
	}
	return nil
}

// ValidateOrder — новый порядок плейлиста: без повторов и только UUID.
// Совпадение с составом плейлиста проверяет репозиторий в транзакции.
func ValidateOrder(ids []TrackID) error {
	if len(unique(ids)) != len(ids) {
		return validation.New("track_ids", "Трек повторяется")
	}
	if errs := uuidErrors("track_ids", ids); len(errs) > 0 {
		return errs
	}
	return nil
}

// normalizeLinks убирает пустые строки и повторы адресов, порядок
// сохраняет: первая ссылка — та, что открывается по клику на трек.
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
		if utf8.RuneCountInString(l.URL) > 2000 {
			return validation.New(path+".url", "Ссылка длиннее 2000 символов")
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

func unique[T comparable](in []T) []T {
	out := make([]T, 0, len(in))
	seen := make(map[T]bool, len(in))
	for _, id := range in {
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

func uuidErrors[T ~string](path string, ids []T) validation.Errors {
	for _, id := range ids {
		if err := validation.Var(string(id), path, "uuid"); err != nil {
			return validation.New(path, "Некорректный идентификатор")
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

// normalizeText — для слов и заметки: переводы строк и табы остаются.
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
