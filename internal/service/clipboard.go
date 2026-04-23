package service

import (
	"context"
	"time"

	"nexus/internal/domain/clipboard"
	"nexus/pkg/pagination"
)

// ClipboardService бизнес-логика работы с буфером обмена
type ClipboardService struct {
	repo clipboard.Repository
}

// NewClipboardService создает сервис буфера обмена
func NewClipboardService(repo clipboard.Repository) *ClipboardService {
	return &ClipboardService{repo: repo}
}

// Create создает новую запись буфера обмена
func (s *ClipboardService) Create(ctx context.Context, dto clipboard.CreateDTO) (*clipboard.Clipboard, error) {
	if err := dto.Validate(); err != nil {
		return nil, err
	}
	c := clipboard.NewClipboard(dto.Message)
	if err := s.repo.Create(ctx, c); err != nil {
		return nil, err
	}
	return c, nil
}

// GetByID получает запись по идентификатору
func (s *ClipboardService) GetByID(ctx context.Context, id clipboard.ClipboardID) (*clipboard.Clipboard, error) {
	return s.repo.GetByID(ctx, id)
}

// List возвращает список записей с пагинацией
func (s *ClipboardService) List(ctx context.Context, params pagination.Params) (*pagination.Result[*clipboard.Clipboard], error) {
	return s.repo.List(ctx, params)
}

// Update обновляет сообщение записи
func (s *ClipboardService) Update(ctx context.Context, id clipboard.ClipboardID, dto clipboard.UpdateDTO) (*clipboard.Clipboard, error) {
	if err := dto.Validate(); err != nil {
		return nil, err
	}
	c, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	c.Message = dto.Message
	c.UpdatedAt = time.Now()
	if err := s.repo.Update(ctx, c); err != nil {
		return nil, err
	}
	return c, nil
}

// Delete удаляет запись по идентификатору
func (s *ClipboardService) Delete(ctx context.Context, id clipboard.ClipboardID) error {
	return s.repo.Delete(ctx, id)
}
