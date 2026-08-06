package service

import (
	"context"
	"errors"
	"log"
	"time"

	"nexus/internal/domain/note"
	"nexus/pkg/pagination"
)

// NoteService бизнес-логика работы с заметками
type NoteService struct {
	repo note.Repository
}

// NewNoteService создает сервис заметок
func NewNoteService(repo note.Repository) *NoteService {
	return &NoteService{repo: repo}
}

// Create создает заметку, в том числе полностью пустую
func (s *NoteService) Create(ctx context.Context, ownerID string, dto note.CreateDTO) (*note.Note, error) {
	dto.Normalize()
	if err := dto.Validate(); err != nil {
		return nil, err
	}

	n := note.NewNote(ownerID, dto.Title, dto.Content)
	if err := s.repo.Create(ctx, n); err != nil {
		return nil, err
	}

	logNote("created", n.OwnerID, n.ID)
	return n, nil
}

// GetByID получает заметку по идентификатору
func (s *NoteService) GetByID(ctx context.Context, ownerID string, id note.NoteID) (*note.Note, error) {
	return s.repo.GetByID(ctx, ownerID, id)
}

// List возвращает список заметок с пагинацией
func (s *NoteService) List(ctx context.Context, ownerID string, filter note.Filter, params pagination.Params) (*pagination.Result[*note.Note], error) {
	return s.repo.List(ctx, ownerID, filter, params)
}

// Update частично обновляет заметку: переданные поля перезаписываются,
// остальные остаются как были. Конфликты не разрешаются — last-write-wins,
// при автосейве по одной заметке идет серия PATCH подряд.
func (s *NoteService) Update(ctx context.Context, ownerID string, id note.NoteID, dto note.UpdateDTO) (*note.Note, error) {
	dto.Normalize()
	if err := dto.Validate(); err != nil {
		return nil, err
	}

	n, err := s.repo.GetByID(ctx, ownerID, id)
	if err != nil {
		return nil, err
	}

	if dto.Title != nil {
		n.Title = *dto.Title
	}
	if dto.Content != nil {
		n.Content = *dto.Content
	}
	// updated_at пересчитывается при любом успешном PATCH, даже если значение
	// поля фактически не изменилось: фронт показывает «Изменена ...» из ответа
	n.UpdatedAt = time.Now().UTC()

	if err := s.repo.Update(ctx, n); err != nil {
		return nil, err
	}

	logNote("updated", n.OwnerID, n.ID)
	return n, nil
}

// Delete удаляет заметку. Идемпотентно: отсутствующая или чужая заметка — не
// ошибка, фронт удаляет оптимистично и повтор не должен показывать ошибку.
func (s *NoteService) Delete(ctx context.Context, ownerID string, id note.NoteID) error {
	err := s.repo.Delete(ctx, ownerID, id)
	if err != nil && !errors.Is(err, note.ErrNotFound) {
		return err
	}

	logNote("deleted", ownerID, id)
	return nil
}

// Share включает публичный доступ к заметке. Идемпотентно: у уже расшаренной
// заметки токен не меняется — иначе двойной клик по «Поделиться» убивал бы
// только что разосланную ссылку.
func (s *NoteService) Share(ctx context.Context, ownerID string, id note.NoteID) (*note.Note, error) {
	n, err := s.repo.GetByID(ctx, ownerID, id)
	if err != nil {
		return nil, err
	}
	if n.IsShared() {
		return n, nil
	}

	n.Share()
	if err := s.repo.UpdateShare(ctx, n); err != nil {
		return nil, err
	}

	logNote("shared", ownerID, id)
	return n, nil
}

// Unshare отзывает публичный доступ. Идемпотентно, как и Delete: у заметки без
// токена работы нет, а отсутствующая или чужая заметка — не ошибка, фронт
// снимает доступ оптимистично.
func (s *NoteService) Unshare(ctx context.Context, ownerID string, id note.NoteID) error {
	n, err := s.repo.GetByID(ctx, ownerID, id)
	if errors.Is(err, note.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if !n.IsShared() {
		return nil
	}

	n.Unshare()
	if err := s.repo.UpdateShare(ctx, n); err != nil && !errors.Is(err, note.ErrNotFound) {
		return err
	}

	logNote("unshared", ownerID, id)
	return nil
}

// GetPublic отдает заметку по публичной ссылке. Владельца тут нет и быть не
// может: единственный ключ доступа — сам токен.
func (s *NoteService) GetPublic(ctx context.Context, token note.ShareToken) (*note.PublicNote, error) {
	n, err := s.repo.GetByShareToken(ctx, token)
	if err != nil {
		return nil, err
	}
	return n.Public(), nil
}

// logNote пишет модифицирующие операции. Заголовок и текст в лог не идут —
// это пользовательский контент. Токен публичной ссылки тоже: он и так осядет
// в access-логе гейтвея как часть URI, дублировать его тут незачем.
func logNote(action, ownerID string, id note.NoteID) {
	log.Printf("note %s owner_id=%s note_id=%s", action, ownerID, id)
}
