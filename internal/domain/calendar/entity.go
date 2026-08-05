package calendar

import (
	"crypto/rand"
	"fmt"
	"time"
)

// NoteID идентификатор замечания
type NoteID string

// Date календарный день в формате YYYY-MM-DD.
// Это дата, а не момент времени: ключ дня фронт формирует из локального времени
// браузера, поэтому дата хранится и отдается строкой как есть. Любая конвертация
// в UTC и обратно увела бы замечание на соседний день у пользователей с TZ != UTC.
type Date string

// Time разбирает дату. Вызывается только на уже проверенном ParseDate значении.
func (d Date) Time() time.Time {
	t, _ := time.Parse(dateLayout, string(d))
	return t
}

// Range диапазон дат, обе границы включительно
type Range struct {
	From Date
	To   Date
}

// Note замечание на календарный день (агрегат).
// OwnerID в payload не уходит: владелец всегда берется из сессии.
type Note struct {
	ID        NoteID    `json:"id"`
	OwnerID   string    `json:"-"`
	Date      Date      `json:"date"`
	Text      string    `json:"text"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// NewNote создает замечание на день
func NewNote(ownerID string, date Date, text string) *Note {
	now := time.Now().UTC()
	return &Note{
		ID:        newID(),
		OwnerID:   ownerID,
		Date:      date,
		Text:      text,
		CreatedAt: now,
		UpdatedAt: now,
	}
}

func newID() NoteID {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return NoteID(fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:]))
}
