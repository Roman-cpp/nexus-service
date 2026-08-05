package service

import (
	"context"
	"errors"
	"log"

	"nexus/internal/domain/calendar"
)

// CalendarService бизнес-логика работы с замечаниями календаря
type CalendarService struct {
	repo calendar.Repository
}

// NewCalendarService создает сервис замечаний календаря
func NewCalendarService(repo calendar.Repository) *CalendarService {
	return &CalendarService{repo: repo}
}

// ListByRange возвращает замечания за диапазон дат
func (s *CalendarService) ListByRange(ctx context.Context, ownerID string, rng calendar.Range) ([]*calendar.Note, error) {
	return s.repo.ListByRange(ctx, ownerID, rng)
}

// GetByDate возвращает замечание конкретного дня
func (s *CalendarService) GetByDate(ctx context.Context, ownerID string, date calendar.Date) (*calendar.Note, error) {
	return s.repo.GetByDate(ctx, ownerID, date)
}

// Upsert создает замечание или перезаписывает текст существующего.
// Клиенту эти случаи различать не нужно, поэтому и там, и там — 200.
func (s *CalendarService) Upsert(ctx context.Context, ownerID string, date calendar.Date, dto calendar.UpsertDTO) (*calendar.Note, error) {
	dto.Normalize()
	if err := dto.Validate(); err != nil {
		return nil, err
	}

	saved, err := s.repo.Upsert(ctx, calendar.NewNote(ownerID, date, dto.Text))
	if err != nil {
		return nil, err
	}

	logCalendarNote("saved", ownerID, saved.Date)
	return saved, nil
}

// Delete удаляет замечание дня. Идемпотентно: отсутствующее или чужое
// замечание — не ошибка, фронт удаляет оптимистично.
func (s *CalendarService) Delete(ctx context.Context, ownerID string, date calendar.Date) error {
	err := s.repo.Delete(ctx, ownerID, date)
	if err != nil && !errors.Is(err, calendar.ErrNotFound) {
		return err
	}

	logCalendarNote("deleted", ownerID, date)
	return nil
}

// logCalendarNote пишет модифицирующие операции. Текст замечания в лог не идет —
// это пользовательский контент.
func logCalendarNote(action, ownerID string, date calendar.Date) {
	log.Printf("calendar note %s owner_id=%s date=%s", action, ownerID, date)
}
