package service

import (
	"context"
	"fmt"
	"log"
	"time"

	"nexus/internal/domain/contact"
	"nexus/internal/domain/event"
	"nexus/internal/domain/push"
)

const (
	// reminderBatch — напоминаний за один захват; пачки идут подряд, пока
	// очередь не опустеет.
	reminderBatch = 100
	// reminderStaleAfter — опоздавшее сильнее напоминание не отправляется:
	// «через час» через три часа только сбивает с толку. Так выглядят
	// напоминания после простоя сервиса и «за день» у мероприятия, которое
	// завели за час до начала.
	reminderStaleAfter = 15 * time.Minute
)

// ReminderWorker раз в interval отправляет наступившие напоминания: о
// мероприятиях и о днях рождения контактов.
type ReminderWorker struct {
	events   event.Repository
	contacts contact.Repository
	push     *PushService
	interval time.Duration
	now      func() time.Time
}

func NewReminderWorker(events event.Repository, contacts contact.Repository, p *PushService, interval time.Duration) *ReminderWorker {
	return &ReminderWorker{events: events, contacts: contacts, push: p, interval: interval, now: time.Now}
}

// Run крутится до отмены ctx.
func (w *ReminderWorker) Run(ctx context.Context) {
	ticker := time.NewTicker(w.interval)
	defer ticker.Stop()

	for {
		w.drain(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (w *ReminderWorker) drain(ctx context.Context) {
	w.drainEvents(ctx)
	if w.contacts != nil {
		w.drainBirthdays(ctx)
	}
}

func (w *ReminderWorker) drainEvents(ctx context.Context) {
	for ctx.Err() == nil {
		now := w.now().UTC()
		due, err := w.events.ClaimDue(ctx, now, reminderBatch)
		if err != nil {
			log.Printf("reminders: claim: %v", err)
			return
		}
		for _, d := range due {
			w.deliver(ctx, now, d)
		}
		if len(due) < reminderBatch {
			return
		}
	}
}

func (w *ReminderWorker) deliver(ctx context.Context, now time.Time, d event.DueReminder) {
	if late := now.Sub(d.FireAt); late > reminderStaleAfter {
		log.Printf("reminders: skip stale event_id=%s offset=%d late=%s", d.EventID, d.OffsetMinutes, late.Round(time.Minute))
		return
	}

	n, err := w.push.SendToOwner(ctx, d.OwnerID, ReminderMessage(d))
	if err != nil {
		log.Printf("reminders: send event_id=%s: %v", d.EventID, err)
		return
	}
	log.Printf("reminders: sent event_id=%s offset=%d devices=%d", d.EventID, d.OffsetMinutes, n)
}

func (w *ReminderWorker) drainBirthdays(ctx context.Context) {
	for ctx.Err() == nil {
		now := w.now().UTC()
		// забранное сразу переносится на следующий год — и отправленное, и
		// опоздавшее: день рождения бывает раз в году
		due, err := w.contacts.ClaimDueBirthdays(ctx, now, reminderBatch, func(c *contact.Contact) *time.Time {
			next, err := c.NextBirthdayReminder(now)
			if err != nil {
				log.Printf("reminders: birthday next contact_id=%s: %v", c.ID, err)
				return nil
			}
			return next
		})
		if err != nil {
			log.Printf("reminders: claim birthdays: %v", err)
			return
		}
		for _, d := range due {
			if late := now.Sub(d.FireAt); late > reminderStaleAfter {
				log.Printf("reminders: skip stale birthday contact_id=%s late=%s", d.Contact.ID, late.Round(time.Minute))
				continue
			}
			n, err := w.push.SendToOwner(ctx, d.Contact.OwnerID, BirthdayMessage(d))
			if err != nil {
				log.Printf("reminders: send birthday contact_id=%s: %v", d.Contact.ID, err)
				continue
			}
			log.Printf("reminders: sent birthday contact_id=%s devices=%d", d.Contact.ID, n)
		}
		if len(due) < reminderBatch {
			return
		}
	}
}

var monthsGenitive = [...]string{"января", "февраля", "марта", "апреля", "мая", "июня",
	"июля", "августа", "сентября", "октября", "ноября", "декабря"}

// BirthdayMessage — «День рождения: Аня Петрова», «Завтра, 12 марта —
// исполнится 30». Дата праздника выводится из момента напоминания: он в
// 09:00 по поясу контакта за BirthdayRemindDays до дня рождения.
func BirthdayMessage(d contact.DueBirthday) push.Message {
	c := d.Contact
	days := 0
	if c.BirthdayRemindDays != nil {
		days = *c.BirthdayRemindDays
	}
	loc, err := time.LoadLocation(c.TimeZone)
	if err != nil {
		loc = time.UTC
	}
	date := d.FireAt.In(loc).AddDate(0, 0, days)

	var body string
	switch days {
	case 0:
		body = "Сегодня"
	case 1:
		body = fmt.Sprintf("Завтра, %d %s", date.Day(), monthsGenitive[date.Month()-1])
	default:
		body = fmt.Sprintf("Через %d дн., %d %s", days, date.Day(), monthsGenitive[date.Month()-1])
	}
	if c.Birthday != nil {
		if year, _, _, err := contact.ParseBirthday(*c.Birthday); err == nil && year != 0 {
			verb := "исполнится"
			if days == 0 {
				verb = "исполняется"
			}
			body += fmt.Sprintf(" — %s %d", verb, date.Year()-year)
		}
	}

	return push.Message{
		Title: "День рождения: " + c.DisplayName(),
		Body:  body,
		URL:   "/contacts/" + string(c.ID),
		Tag:   "birthday-" + string(c.ID),
	}
}

// ReminderMessage — текст уведомления: «Через час в 19:00 · ВТБ Арена».
func ReminderMessage(d event.DueReminder) push.Message {
	body := reminderLead(d.OffsetMinutes, d.StartTime == nil)
	if d.StartTime != nil && d.OffsetMinutes > 0 {
		body += " в " + *d.StartTime
	}
	if d.Place != "" {
		body += " · " + d.Place
	}
	return push.Message{
		Title: d.Title,
		Body:  body,
		URL:   "/events/" + string(d.EventID),
		// одно мероприятие — одно уведомление: следующее напоминание
		// заменяет предыдущее, а не копится стопкой
		Tag: "event-" + string(d.EventID),
	}
}

// reminderLead — «когда»: у мероприятия на весь день счет идет днями (его
// напоминания срабатывают в 09:00), у назначенного на время — до минут.
func reminderLead(offset int, allDay bool) string {
	const day = 24 * 60
	switch {
	case allDay && offset == 0:
		return "Сегодня"
	case offset == 0:
		return "Начинается сейчас"
	case offset == day:
		return "Завтра"
	case offset == 7*day:
		return "Через неделю"
	case offset%day == 0:
		return fmt.Sprintf("Через %d дн.", offset/day)
	case offset == 60:
		return "Через час"
	case offset%60 == 0:
		return fmt.Sprintf("Через %d ч", offset/60)
	case offset > 60:
		return fmt.Sprintf("Через %d ч %d мин", offset/60, offset%60)
	default:
		return fmt.Sprintf("Через %d мин", offset)
	}
}
