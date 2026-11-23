// Package movie — личный список фильмов: карточка с годом и описанием и
// ссылками на сервисы, где фильм можно посмотреть. Сами видео сервис не
// хранит.
package movie

import (
	"crypto/rand"
	"errors"
	"fmt"
	"time"
)

type ID string

// Status — хочу посмотреть или уже посмотрел.
type Status string

const (
	StatusWant    Status = "want"
	StatusWatched Status = "watched"
)

// Перечисления для валидатора: те же списки стоят в CHECK миграции 000012.
// Новое значение нужно добавить в оба места.
const (
	statusRule = "oneof=want watched"
	sortRule   = "oneof=updated added title year"
)

const (
	// MaxLinks и MaxLinkLabel — ссылки лежат в JSONB, CHECK-ами их не
	// выразить, поэтому только здесь.
	MaxLinks     = 10
	MaxLinkLabel = 100
	MaxURL       = 2000
	// MinYear — год первых фильмов с запасом; CHECK миграции тот же.
	MinYear = 1800
	MaxYear = 3000
)

var (
	// ErrNotFound фильма нет либо он чужой — снаружи неразличимо (IDOR).
	ErrNotFound = errors.New("movie: not found")
	// ErrNoPoster у фильма нет постера.
	ErrNoPoster = errors.New("movie: no poster")
)

// Link где посмотреть фильм. Подпись необязательна: название сервиса фронт
// определяет по домену.
type Link struct {
	URL   string `json:"url"`
	Label string `json:"label"`
}

type Movie struct {
	ID          ID      `json:"id"`
	OwnerID     string  `json:"-"`
	Title       string  `json:"title"`
	Year        *int    `json:"year"`
	Description string  `json:"description"`
	Links       []Link  `json:"links"`
	Status      Status  `json:"status"`
	PosterKey   *string `json:"-"`
	// PosterVersion — 0, если постера нет; клиент кладет ее в адрес картинки.
	PosterVersion int64     `json:"poster_version"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

func New(ownerID string, dto CreateDTO) *Movie {
	now := time.Now().UTC()
	return &Movie{
		ID:          ID(newID()),
		OwnerID:     ownerID,
		Title:       dto.Title,
		Year:        dto.Year,
		Description: dto.Description,
		Links:       dto.Links,
		Status:      dto.Status,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
}

func newID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	// версия 4 и вариант RFC 4122: валидатор uuid их проверяет
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}
