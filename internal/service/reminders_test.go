package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"nexus/internal/domain/contact"
	"nexus/internal/domain/event"
	"nexus/internal/domain/push"
)

type fakePushRepo struct {
	subs    []*push.Subscription
	deleted []string
}

func (r *fakePushRepo) Save(context.Context, *push.Subscription) error { return nil }
func (r *fakePushRepo) Delete(context.Context, string, string) error   { return nil }
func (r *fakePushRepo) DeleteGone(_ context.Context, endpoint string) error {
	r.deleted = append(r.deleted, endpoint)
	return nil
}
func (r *fakePushRepo) ListByOwner(_ context.Context, owner string) ([]*push.Subscription, error) {
	var out []*push.Subscription
	for _, s := range r.subs {
		if s.OwnerID == owner {
			out = append(out, s)
		}
	}
	return out, nil
}

// fakeSender — ответы по endpoint: nil, ErrGone или другая ошибка.
type fakeSender struct {
	results map[string]error
	sent    []push.Message
}

func (s *fakeSender) Send(_ context.Context, sub *push.Subscription, m push.Message) error {
	if err := s.results[sub.Endpoint]; err != nil {
		return err
	}
	s.sent = append(s.sent, m)
	return nil
}

func TestSendToOwner(t *testing.T) {
	repo := &fakePushRepo{subs: []*push.Subscription{
		{Endpoint: "phone", OwnerID: "u"},
		{Endpoint: "old-laptop", OwnerID: "u"},
		{Endpoint: "flaky", OwnerID: "u"},
		{Endpoint: "someone-else", OwnerID: "other"},
	}}
	sender := &fakeSender{results: map[string]error{
		"old-laptop": push.ErrGone,
		"flaky":      errors.New("push service 500"),
	}}
	svc := NewPushService(repo, sender, "pub")

	n, err := svc.SendToOwner(context.Background(), "u", push.Message{Title: "x"})
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Errorf("delivered = %d, want 1 (only phone)", n)
	}
	if len(repo.deleted) != 1 || repo.deleted[0] != "old-laptop" {
		t.Errorf("deleted = %v, want only the gone subscription", repo.deleted)
	}

	if _, err := NewPushService(repo, nil, "").SendToOwner(context.Background(), "u", push.Message{}); !errors.Is(err, push.ErrDisabled) {
		t.Errorf("disabled service: err = %v, want ErrDisabled", err)
	}
}

// fakeEvents отдает очередь один раз; остальные методы репозитория воркеру
// не нужны — вызов любого из них уронит тест на nil-интерфейсе.
type fakeEvents struct {
	event.Repository
	due []event.DueReminder
}

func (f *fakeEvents) ClaimDue(context.Context, time.Time, int) ([]event.DueReminder, error) {
	out := f.due
	f.due = nil
	return out, nil
}

func TestReminderWorkerSkipsStale(t *testing.T) {
	now := time.Date(2026, 11, 20, 18, 0, 0, 0, time.UTC)
	events := &fakeEvents{due: []event.DueReminder{
		{EventID: "fresh", OwnerID: "u", Title: "Свежее", OffsetMinutes: 60, FireAt: now.Add(-time.Minute)},
		{EventID: "stale", OwnerID: "u", Title: "Опоздавшее", OffsetMinutes: 60, FireAt: now.Add(-2 * time.Hour)},
	}}
	sender := &fakeSender{}
	repo := &fakePushRepo{subs: []*push.Subscription{{Endpoint: "phone", OwnerID: "u"}}}

	w := NewReminderWorker(events, nil, NewPushService(repo, sender, "pub"), time.Minute)
	w.now = func() time.Time { return now }
	w.drain(context.Background())

	if len(sender.sent) != 1 || sender.sent[0].Title != "Свежее" {
		t.Fatalf("sent = %+v, want only the fresh reminder", sender.sent)
	}
	if sender.sent[0].URL != "/events/fresh" || sender.sent[0].Tag != "event-fresh" {
		t.Errorf("message = %+v", sender.sent[0])
	}
}

func TestReminderMessage(t *testing.T) {
	at := func(s string) *string { return &s }
	tests := []struct {
		d    event.DueReminder
		want string
	}{
		{event.DueReminder{OffsetMinutes: 60, StartTime: at("19:00"), Place: "ВТБ Арена"}, "Через час в 19:00 · ВТБ Арена"},
		{event.DueReminder{OffsetMinutes: 1440, StartTime: at("19:00")}, "Завтра в 19:00"},
		{event.DueReminder{OffsetMinutes: 0, StartTime: at("19:00")}, "Начинается сейчас"},
		{event.DueReminder{OffsetMinutes: 15, StartTime: at("09:30")}, "Через 15 мин в 09:30"},
		{event.DueReminder{OffsetMinutes: 180, StartTime: at("09:30")}, "Через 3 ч в 09:30"},
		{event.DueReminder{OffsetMinutes: 0, Place: "Тульская обл."}, "Сегодня · Тульская обл."},
		{event.DueReminder{OffsetMinutes: 1440}, "Завтра"},
		{event.DueReminder{OffsetMinutes: 10080}, "Через неделю"},
		{event.DueReminder{OffsetMinutes: 2880}, "Через 2 дн."},
	}
	for _, tt := range tests {
		if got := ReminderMessage(tt.d).Body; got != tt.want {
			t.Errorf("offset %d: %q, want %q", tt.d.OffsetMinutes, got, tt.want)
		}
	}
}

func TestBirthdayMessage(t *testing.T) {
	at := func(s string) time.Time { v, _ := time.Parse(time.RFC3339, s); return v }
	ptr := func(v string) *string { return &v }
	days := func(v int) *int { return &v }

	tests := []struct {
		c     contact.Contact
		fire  string
		title string
		body  string
	}{
		{contact.Contact{FirstName: "Аня", LastName: "Петрова", Birthday: ptr("1996-11-20"), BirthdayRemindDays: days(0), TimeZone: "Europe/Moscow"},
			"2026-11-20T06:00:00Z", "День рождения: Аня Петрова", "Сегодня — исполняется 30"},
		{contact.Contact{FirstName: "Аня", Birthday: ptr("1996-11-20"), BirthdayRemindDays: days(1), TimeZone: "Europe/Moscow"},
			"2026-11-19T06:00:00Z", "День рождения: Аня", "Завтра, 20 ноября — исполнится 30"},
		{contact.Contact{Company: "ООО Ромашка", Birthday: ptr("--03-12"), BirthdayRemindDays: days(7), TimeZone: "Europe/Moscow"},
			"2027-03-05T06:00:00Z", "День рождения: ООО Ромашка", "Через 7 дн., 12 марта"},
	}
	for _, tt := range tests {
		c := tt.c
		c.ID = "c1"
		m := BirthdayMessage(contact.DueBirthday{Contact: &c, FireAt: at(tt.fire)})
		if m.Title != tt.title || m.Body != tt.body {
			t.Errorf("got %q / %q, want %q / %q", m.Title, m.Body, tt.title, tt.body)
		}
		if m.URL != "/contacts/c1" || m.Tag != "birthday-c1" {
			t.Errorf("url/tag = %q %q", m.URL, m.Tag)
		}
	}
}
