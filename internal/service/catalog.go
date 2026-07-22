package service

import (
	"context"
	"strings"
	"time"

	"nexus/internal/domain/catalog"
)

type CatalogService struct {
	repo catalog.Repository
}

func NewCatalogService(repo catalog.Repository) *CatalogService {
	return &CatalogService{repo: repo}
}

func (s *CatalogService) Create(ctx context.Context, ownerID string, dto *catalog.CreateDTO) (*catalog.Catalog, error) {
	name := strings.TrimSpace(dto.Name)
	if name == "" {
		return nil, catalog.ErrInvalidName
	}

	if dto.ParentID != nil {
		if _, err := s.repo.GetByID(ctx, ownerID, *dto.ParentID); err != nil {
			return nil, err
		}
	}

	if err := s.ensureNameFree(ctx, ownerID, dto.ParentID, name, ""); err != nil {
		return nil, err
	}

	c := catalog.NewCatalog(ownerID, name, dto.ParentID)
	if err := s.repo.Create(ctx, c); err != nil {
		return nil, err
	}
	return c, nil
}

func (s *CatalogService) GetByID(ctx context.Context, ownerID string, id catalog.CatalogID) (*catalog.Catalog, error) {
	return s.repo.GetByID(ctx, ownerID, id)
}

func (s *CatalogService) ListByParent(ctx context.Context, ownerID string, parentID *catalog.CatalogID) ([]*catalog.Catalog, error) {
	return s.repo.ListByParent(ctx, ownerID, parentID)
}

func (s *CatalogService) Update(ctx context.Context, ownerID string, id catalog.CatalogID, dto *catalog.UpdateDTO) (*catalog.Catalog, error) {
	name := strings.TrimSpace(dto.Name)
	if name == "" {
		return nil, catalog.ErrInvalidName
	}

	c, err := s.repo.GetByID(ctx, ownerID, id)
	if err != nil {
		return nil, err
	}

	if err := s.ensureNameFree(ctx, ownerID, c.ParentID, name, id); err != nil {
		return nil, err
	}

	c.Name = name
	c.UpdatedAt = time.Now()
	if err := s.repo.Update(ctx, c); err != nil {
		return nil, err
	}
	return c, nil
}

func (s *CatalogService) Delete(ctx context.Context, ownerID string, id catalog.CatalogID) error {
	if _, err := s.repo.GetByID(ctx, ownerID, id); err != nil {
		return err
	}
	hasChildren, err := s.repo.HasChildren(ctx, id)
	if err != nil {
		return err
	}
	if hasChildren {
		return catalog.ErrCatalogNotEmpty
	}
	return s.repo.Delete(ctx, ownerID, id)
}

// ensureNameFree проверяет отсутствие каталога с таким же именем среди siblings.
// excludeID исключает сам каталог из проверки (используется при переименовании).
func (s *CatalogService) ensureNameFree(ctx context.Context, ownerID string, parentID *catalog.CatalogID, name string, excludeID catalog.CatalogID) error {
	siblings, err := s.repo.ListByParent(ctx, ownerID, parentID)
	if err != nil {
		return err
	}
	for _, sib := range siblings {
		if sib.ID == excludeID {
			continue
		}
		if strings.EqualFold(sib.Name, name) {
			return catalog.ErrNameTaken
		}
	}
	return nil
}
