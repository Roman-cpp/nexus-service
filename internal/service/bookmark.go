package service

import (
	"context"
	"errors"
	"time"

	"nexus/internal/domain/bookmark"
	"nexus/pkg/pagination"
)

// BookmarkService бизнес-логика менеджера закладок
type BookmarkService struct {
	repo bookmark.Repository
}

// NewBookmarkService создает сервис менеджера закладок
func NewBookmarkService(repo bookmark.Repository) *BookmarkService {
	return &BookmarkService{repo: repo}
}

// Create создает новую закладку; недостающие теги создаются автоматически
func (s *BookmarkService) Create(ctx context.Context, dto bookmark.CreateDTO) (*bookmark.Bookmark, error) {
	if err := dto.Validate(); err != nil {
		return nil, err
	}
	if err := s.checkGroup(ctx, dto.GroupID); err != nil {
		return nil, err
	}
	tags, err := s.resolveTags(ctx, dto.TagNames)
	if err != nil {
		return nil, err
	}
	b := bookmark.NewBookmark(dto.URL, dto.Title, dto.Description, dto.GroupID, tags)
	if err := s.repo.CreateBookmark(ctx, b); err != nil {
		return nil, err
	}
	return b, nil
}

// GetByID получает закладку по идентификатору
func (s *BookmarkService) GetByID(ctx context.Context, id bookmark.BookmarkID) (*bookmark.Bookmark, error) {
	return s.repo.GetBookmarkByID(ctx, id)
}

// List возвращает список закладок с фильтрацией и пагинацией
func (s *BookmarkService) List(ctx context.Context, filter bookmark.Filter, params pagination.Params) (*pagination.Result[*bookmark.Bookmark], error) {
	filter.Tag = bookmark.NormalizeTagName(filter.Tag)
	return s.repo.ListBookmarks(ctx, filter, params)
}

// Update полностью обновляет закладку, включая группу и набор тегов
func (s *BookmarkService) Update(ctx context.Context, id bookmark.BookmarkID, dto bookmark.UpdateDTO) (*bookmark.Bookmark, error) {
	if err := dto.Validate(); err != nil {
		return nil, err
	}
	if err := s.checkGroup(ctx, dto.GroupID); err != nil {
		return nil, err
	}
	b, err := s.repo.GetBookmarkByID(ctx, id)
	if err != nil {
		return nil, err
	}
	tags, err := s.resolveTags(ctx, dto.TagNames)
	if err != nil {
		return nil, err
	}
	b.URL = dto.URL
	b.Title = dto.Title
	b.Description = dto.Description
	b.GroupID = dto.GroupID
	b.Tags = tags
	b.UpdatedAt = time.Now()
	if err := s.repo.UpdateBookmark(ctx, b); err != nil {
		return nil, err
	}
	return b, nil
}

// Delete удаляет закладку по идентификатору
func (s *BookmarkService) Delete(ctx context.Context, id bookmark.BookmarkID) error {
	return s.repo.DeleteBookmark(ctx, id)
}

// CreateGroup создает новую группу закладок
func (s *BookmarkService) CreateGroup(ctx context.Context, dto bookmark.CreateGroupDTO) (*bookmark.Group, error) {
	if err := dto.Validate(); err != nil {
		return nil, err
	}
	g := bookmark.NewGroup(dto.Name)
	if err := s.repo.CreateGroup(ctx, g); err != nil {
		return nil, err
	}
	return g, nil
}

// GetGroupByID получает группу по идентификатору
func (s *BookmarkService) GetGroupByID(ctx context.Context, id bookmark.GroupID) (*bookmark.Group, error) {
	return s.repo.GetGroupByID(ctx, id)
}

// ListGroups возвращает все группы закладок
func (s *BookmarkService) ListGroups(ctx context.Context) ([]*bookmark.Group, error) {
	return s.repo.ListGroups(ctx)
}

// UpdateGroup переименовывает группу
func (s *BookmarkService) UpdateGroup(ctx context.Context, id bookmark.GroupID, dto bookmark.UpdateGroupDTO) (*bookmark.Group, error) {
	if err := dto.Validate(); err != nil {
		return nil, err
	}
	g, err := s.repo.GetGroupByID(ctx, id)
	if err != nil {
		return nil, err
	}
	g.Name = dto.Name
	g.UpdatedAt = time.Now()
	if err := s.repo.UpdateGroup(ctx, g); err != nil {
		return nil, err
	}
	return g, nil
}

// DeleteGroup удаляет группу; закладки группы остаются без группы
func (s *BookmarkService) DeleteGroup(ctx context.Context, id bookmark.GroupID) error {
	return s.repo.DeleteGroup(ctx, id)
}

// CreateTag создает новый тег
func (s *BookmarkService) CreateTag(ctx context.Context, dto bookmark.CreateTagDTO) (*bookmark.Tag, error) {
	if err := dto.Validate(); err != nil {
		return nil, err
	}
	t := bookmark.NewTag(bookmark.NormalizeTagName(dto.Name))
	if err := s.repo.CreateTag(ctx, t); err != nil {
		return nil, err
	}
	return t, nil
}

// ListTags возвращает все теги
func (s *BookmarkService) ListTags(ctx context.Context) ([]*bookmark.Tag, error) {
	return s.repo.ListTags(ctx)
}

// DeleteTag удаляет тег и снимает его со всех закладок
func (s *BookmarkService) DeleteTag(ctx context.Context, id bookmark.TagID) error {
	return s.repo.DeleteTag(ctx, id)
}

func (s *BookmarkService) checkGroup(ctx context.Context, id *bookmark.GroupID) error {
	if id == nil {
		return nil
	}
	_, err := s.repo.GetGroupByID(ctx, *id)
	return err
}

// resolveTags находит теги по именам, создавая недостающие
func (s *BookmarkService) resolveTags(ctx context.Context, names []string) ([]*bookmark.Tag, error) {
	tags := make([]*bookmark.Tag, 0, len(names))
	seen := make(map[string]bool, len(names))
	for _, name := range names {
		name = bookmark.NormalizeTagName(name)
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true

		t, err := s.repo.GetTagByName(ctx, name)
		if errors.Is(err, bookmark.ErrTagNotFound) {
			t = bookmark.NewTag(name)
			err = s.repo.CreateTag(ctx, t)
		}
		if err != nil {
			return nil, err
		}
		tags = append(tags, t)
	}
	return tags, nil
}
