package event

import (
	"fmt"
	"slices"
	"time"

	"nexus/pkg/validation"
)

const (
	// MaxReminders — больше пяти напоминаний на одно мероприятие не нужно
	// никому, а без предела форма превратилась бы в спам-машину.
	MaxReminders = 5
	// MaxReminderOffset — четыре недели в минутах.
	MaxReminderOffset = 4 * 7 * 24 * 60
	// allDayHour — от какого часа отсчитываются напоминания мероприятия на
	// весь день: «за день» приходит в 09:00 накануне, а не в полночь.
	allDayHour = 9
)

// Reminder — одно напоминание: за OffsetMinutes до начала, в момент FireAt.
type Reminder struct {
	OffsetMinutes int
	FireAt        time.Time
}

// StartsAt — начало мероприятия как момент на шкале UTC: дата и время
// «по часам на стене» в его поясе. У мероприятия на весь день — 09:00.
func (e *Event) StartsAt() (time.Time, error) {
	loc, err := time.LoadLocation(e.TimeZone)
	if err != nil {
		return time.Time{}, fmt.Errorf("event %s: time zone %q: %w", e.ID, e.TimeZone, err)
	}

	clock := fmt.Sprintf("%02d:00", allDayHour)
	if e.StartTime != nil {
		clock = *e.StartTime
	}
	// ParseInLocation сам разрешает переход на летнее время: несуществующее
	// 02:30 уезжает вперед, а не дает ошибку
	return time.ParseInLocation("2006-01-02 15:04", string(e.StartsOn)+" "+clock, loc)
}

// Schedule — напоминания мероприятия с моментами срабатывания. Считается
// заново при каждом сохранении: сдвинули время — сдвинулись и напоминания.
func (e *Event) Schedule() ([]Reminder, error) {
	if len(e.Reminders) == 0 {
		return nil, nil
	}
	start, err := e.StartsAt()
	if err != nil {
		return nil, err
	}

	out := make([]Reminder, 0, len(e.Reminders))
	for _, offset := range e.Reminders {
		out = append(out, Reminder{
			OffsetMinutes: offset,
			FireAt:        start.Add(-time.Duration(offset) * time.Minute).UTC(),
		})
	}
	return out, nil
}

// normalizeReminders — по возрастанию и без повторов: порядок в ответе
// стабилен, а двойной клик по «за час» не заводит два напоминания.
// Пустой срез, а не nil: в JSON — [], а не null.
func normalizeReminders(offsets []int) []int {
	out := append([]int{}, offsets...)
	slices.Sort(out)
	return slices.Compact(out)
}

func validateReminders(errs *validation.Errors, offsets []int) {
	if len(offsets) > MaxReminders {
		*errs = append(*errs, validation.New("reminders", fmt.Sprintf("Не больше %d напоминаний", MaxReminders))...)
		return
	}
	for _, offset := range offsets {
		if offset < 0 || offset > MaxReminderOffset {
			*errs = append(*errs, validation.New("reminders", "Напоминание — от момента начала до четырех недель раньше")...)
			return
		}
	}
}

// DueReminder — напоминание, которое пора отправить, вместе с тем, что
// нужно для текста уведомления.
type DueReminder struct {
	EventID       EventID
	OwnerID       string
	Title         string
	StartsOn      string
	StartTime     *string
	Place         string
	OffsetMinutes int
	FireAt        time.Time
}
