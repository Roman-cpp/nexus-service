package event

import (
	"crypto/rand"
	"fmt"
	"time"

	"nexus/internal/domain/calendar"
	"nexus/internal/domain/catalog"
	"nexus/internal/domain/fileshare"
)

// EventID идентификатор мероприятия
type EventID string

// Status отношение пользователя к мероприятию. «Был» не ставится сам по
// прошествии даты: пользователь мог и не пойти, это решает только он.
type Status string

const (
	StatusPlanned   Status = "planned"
	StatusGoing     Status = "going"
	StatusAttended  Status = "attended"
	StatusCancelled Status = "cancelled"
)

// Event мероприятие (агрегат).
//
// Даты и время — «по часам на стене», строками: StartsOn/EndsOn в формате
// YYYY-MM-DD, StartTime/EndTime — HH:MM. StartTime nil — мероприятие на
// весь день. TimeZone — IANA-пояс, в котором мероприятие заведено: по нему
// время переводится в момент на шкале UTC (напоминания).
//
// OwnerID в payload не уходит: владелец всегда берется из сессии.
type Event struct {
	ID        EventID       `json:"id"`
	OwnerID   string        `json:"-"`
	Title     string        `json:"title"`
	StartsOn  calendar.Date `json:"starts_on"`
	EndsOn    calendar.Date `json:"ends_on"`
	StartTime *string       `json:"start_time"`
	EndTime   *string       `json:"end_time"`
	TimeZone  string        `json:"time_zone"`
	Place     string        `json:"place"`
	PlaceURL  string        `json:"place_url"`
	// Note — заметка в Markdown, хранится и отдается как plain text:
	// рендер и экранирование — ответственность фронта.
	Note   string `json:"note"`
	Status Status `json:"status"`
	// CatalogID — каталог «Диска» для файлов мероприятия; nil, пока в
	// мероприятие ничего не загружали.
	CatalogID *catalog.CatalogID `json:"catalog_id"`
	// Reminders — за сколько минут до начала напомнить, по возрастанию.
	// Пустой список — без напоминаний.
	Reminders []int `json:"reminders"`
	// FilesCount считается запросом, в таблице events его нет.
	FilesCount int       `json:"files_count"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

// Details мероприятие вместе с прикрепленными файлами — ответ на чтение
// одного мероприятия. В списке файлов нет: там хватает FilesCount.
type Details struct {
	*Event
	Files []*fileshare.FileShare `json:"files"`
}

// NewEvent собирает мероприятие из уже нормализованного CreateDTO.
func NewEvent(ownerID string, dto CreateDTO) *Event {
	now := time.Now().UTC()
	e := &Event{
		ID:        newID(),
		OwnerID:   ownerID,
		Title:     dto.Title,
		StartsOn:  calendar.Date(dto.StartsOn),
		EndsOn:    calendar.Date(dto.EndsOn),
		StartTime: emptyToNil(dto.StartTime),
		EndTime:   emptyToNil(dto.EndTime),
		TimeZone:  dto.TimeZone,
		Place:     dto.Place,
		PlaceURL:  dto.PlaceURL,
		Note:      dto.Note,
		Status:    Status(dto.Status),
		Reminders: normalizeReminders(dto.Reminders),
		CreatedAt: now,
		UpdatedAt: now,
	}
	// Конец не задан — однодневное мероприятие.
	if e.EndsOn == "" {
		e.EndsOn = e.StartsOn
	}
	if e.Status == "" {
		e.Status = StatusPlanned
	}
	return e
}

// Apply переносит в мероприятие переданные поля UpdateDTO. Проверка —
// после, на итоговом состоянии (Validate): правила вроде «конец не раньше
// начала» касаются пары полей, и только одно из них могло прийти в запросе.
func (e *Event) Apply(dto UpdateDTO) {
	if dto.Title != nil {
		e.Title = *dto.Title
	}
	if dto.StartsOn != nil {
		e.StartsOn = calendar.Date(*dto.StartsOn)
	}
	if dto.EndsOn != nil {
		e.EndsOn = calendar.Date(*dto.EndsOn)
	}
	// Пустая строка у времени — «очистить»: так приходит JSON null.
	if dto.StartTime != nil {
		e.StartTime = emptyToNil(*dto.StartTime)
	}
	if dto.EndTime != nil {
		e.EndTime = emptyToNil(*dto.EndTime)
	}
	if dto.TimeZone != nil {
		e.TimeZone = *dto.TimeZone
	}
	if dto.Place != nil {
		e.Place = *dto.Place
	}
	if dto.PlaceURL != nil {
		e.PlaceURL = *dto.PlaceURL
	}
	if dto.Note != nil {
		e.Note = *dto.Note
	}
	if dto.Status != nil {
		e.Status = Status(*dto.Status)
	}
	if dto.Reminders != nil {
		e.Reminders = normalizeReminders(*dto.Reminders)
	}
	e.UpdatedAt = time.Now().UTC()
}

func emptyToNil(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func newID() EventID {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return EventID(fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:]))
}
