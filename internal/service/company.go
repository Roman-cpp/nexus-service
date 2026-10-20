package service

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"time"

	"nexus/internal/domain/company"
	"nexus/internal/domain/contact"
	"nexus/pkg/pagination"
	"nexus/pkg/validation"
)

// ErrBadLogo — загружено не изображение или слишком большое.
var ErrBadLogo = errors.New("company: bad logo")

type CompanyService struct {
	repo     company.Repository
	contacts contact.Repository
	storage  company.LogoStorage
	now      func() time.Time
}

func NewCompanyService(repo company.Repository, contacts contact.Repository, storage company.LogoStorage) *CompanyService {
	return &CompanyService{repo: repo, contacts: contacts, storage: storage, now: time.Now}
}

func (s *CompanyService) Create(ctx context.Context, ownerID string, f company.Fields) (*company.Company, error) {
	f.Normalize()
	if err := f.Validate(); err != nil {
		return nil, err
	}
	c := company.New(ownerID, f)
	if err := s.repo.Create(ctx, c); err != nil {
		return nil, err
	}
	logCompany("created", ownerID, c.ID)
	return c, nil
}

// GetByID — компания с сотрудниками.
func (s *CompanyService) GetByID(ctx context.Context, ownerID string, id company.CompanyID) (*company.Details, error) {
	c, err := s.repo.GetByID(ctx, ownerID, id)
	if err != nil {
		return nil, err
	}
	employees, err := s.repo.Employees(ctx, ownerID, id)
	if err != nil {
		return nil, err
	}
	return &company.Details{Company: c, Employees: employees}, nil
}

func (s *CompanyService) List(ctx context.Context, ownerID string, f company.Filter, p pagination.Params) (*pagination.Result[*company.Company], error) {
	return s.repo.List(ctx, ownerID, f, p)
}

func (s *CompanyService) ListTags(ctx context.Context, ownerID string) ([]company.TagCount, error) {
	return s.repo.ListTags(ctx, ownerID)
}

func (s *CompanyService) Replace(ctx context.Context, ownerID string, id company.CompanyID, f company.Fields) (*company.Company, error) {
	f.Normalize()
	if err := f.Validate(); err != nil {
		return nil, err
	}
	c, err := s.repo.GetByID(ctx, ownerID, id)
	if err != nil {
		return nil, err
	}
	c.Replace(f)
	if err := s.repo.Update(ctx, c); err != nil {
		return nil, err
	}
	logCompany("updated", ownerID, id)
	return c, nil
}

// Delete удаляет компанию с журналом и логотипом; контакты остаются.
// Идемпотентно.
func (s *CompanyService) Delete(ctx context.Context, ownerID string, id company.CompanyID) error {
	c, err := s.repo.GetByID(ctx, ownerID, id)
	if errors.Is(err, company.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := s.repo.Delete(ctx, ownerID, id); err != nil && !errors.Is(err, company.ErrNotFound) {
		return err
	}
	if c.LogoKey != nil {
		s.deleteObject(ctx, *c.LogoKey)
	}
	logCompany("deleted", ownerID, id)
	return nil
}

func (s *CompanyService) SetLogo(ctx context.Context, ownerID string, id company.CompanyID, r io.Reader) (*company.Company, error) {
	c, err := s.repo.GetByID(ctx, ownerID, id)
	if err != nil {
		return nil, err
	}
	data, format, problem, err := readImage(r)
	if err != nil {
		return nil, err
	}
	if problem != "" {
		return nil, fmt.Errorf("%w: %s", ErrBadLogo, problem)
	}

	version := s.now().UnixMilli()
	key := fmt.Sprintf("companies/%s/%s/%d.%s", ownerID, id, version, format)
	if err := s.storage.Put(ctx, key, bytes.NewReader(data)); err != nil {
		return nil, err
	}
	if err := s.repo.SetLogo(ctx, ownerID, id, &key, version); err != nil {
		s.deleteObject(ctx, key)
		return nil, err
	}
	if c.LogoKey != nil {
		s.deleteObject(ctx, *c.LogoKey)
	}
	c.LogoKey, c.LogoVersion = &key, version
	logCompany("logo set", ownerID, id)
	return c, nil
}

func (s *CompanyService) DeleteLogo(ctx context.Context, ownerID string, id company.CompanyID) error {
	c, err := s.repo.GetByID(ctx, ownerID, id)
	if err != nil {
		return err
	}
	if c.LogoKey == nil {
		return nil
	}
	if err := s.repo.SetLogo(ctx, ownerID, id, nil, 0); err != nil {
		return err
	}
	s.deleteObject(ctx, *c.LogoKey)
	return nil
}

func (s *CompanyService) Logo(ctx context.Context, ownerID string, id company.CompanyID) (io.ReadSeekCloser, string, *company.Company, error) {
	c, err := s.repo.GetByID(ctx, ownerID, id)
	if err != nil {
		return nil, "", nil, err
	}
	if c.LogoKey == nil {
		return nil, "", nil, company.ErrNoLogo
	}
	rc, err := s.storage.Get(ctx, *c.LogoKey)
	if err != nil {
		return nil, "", nil, err
	}
	return rc, imageContentType(*c.LogoKey), c, nil
}

func (s *CompanyService) ListInteractions(ctx context.Context, ownerID string, id company.CompanyID, p pagination.Params) (*pagination.Result[*company.Interaction], error) {
	if _, err := s.repo.GetByID(ctx, ownerID, id); err != nil {
		return nil, err
	}
	return s.repo.ListInteractions(ctx, ownerID, id, p)
}

func (s *CompanyService) AddInteraction(ctx context.Context, ownerID string, id company.CompanyID, f company.InteractionFields) (*company.Interaction, error) {
	if err := s.checkInteraction(ctx, ownerID, &f); err != nil {
		return nil, err
	}
	if _, err := s.repo.GetByID(ctx, ownerID, id); err != nil {
		return nil, err
	}
	i := company.NewInteraction(ownerID, id, f)
	if err := s.repo.CreateInteraction(ctx, i); err != nil {
		return nil, err
	}
	// с подписью «с кем» из базы, как в списке
	return s.repo.GetInteraction(ctx, ownerID, i.ID)
}

func (s *CompanyService) ReplaceInteraction(ctx context.Context, ownerID string, companyID company.CompanyID, id company.InteractionID, f company.InteractionFields) (*company.Interaction, error) {
	if err := s.checkInteraction(ctx, ownerID, &f); err != nil {
		return nil, err
	}
	i, err := s.repo.GetInteraction(ctx, ownerID, id)
	if err != nil {
		return nil, err
	}
	if i.CompanyID != companyID {
		return nil, company.ErrInteraction
	}
	i.Replace(f)
	if err := s.repo.UpdateInteraction(ctx, i); err != nil {
		return nil, err
	}
	return s.repo.GetInteraction(ctx, ownerID, id)
}

// DeleteInteraction идемпотентен.
func (s *CompanyService) DeleteInteraction(ctx context.Context, ownerID string, companyID company.CompanyID, id company.InteractionID) error {
	i, err := s.repo.GetInteraction(ctx, ownerID, id)
	if errors.Is(err, company.ErrInteraction) {
		return nil
	}
	if err != nil {
		return err
	}
	if i.CompanyID != companyID {
		return nil
	}
	return s.repo.DeleteInteraction(ctx, ownerID, id)
}

// checkInteraction — нормализация, проверка и то, что контакт «с кем» —
// свой: чужой id выглядит так же, как несуществующий.
func (s *CompanyService) checkInteraction(ctx context.Context, ownerID string, f *company.InteractionFields) error {
	f.Normalize()
	if err := f.Validate(); err != nil {
		return err
	}
	if f.ContactID != nil {
		if _, err := s.contacts.GetByID(ctx, ownerID, contact.ContactID(*f.ContactID)); err != nil {
			if errors.Is(err, contact.ErrNotFound) {
				return validation.New("contact_id", "Контакт не найден")
			}
			return err
		}
	}
	return nil
}

func (s *CompanyService) deleteObject(ctx context.Context, key string) {
	if err := s.storage.Delete(context.WithoutCancel(ctx), key); err != nil {
		log.Printf("company logo: orphaned storage object: %v", err)
	}
}

func logCompany(action, ownerID string, id company.CompanyID) {
	log.Printf("company %s owner_id=%s company_id=%s", action, ownerID, id)
}
