package service

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"sort"
	"time"

	"nexus/internal/domain/company"
	"nexus/internal/domain/contact"
	"nexus/pkg/pagination"
	"nexus/pkg/validation"
)

type ContactService struct {
	repo      contact.Repository
	companies company.Repository
	storage   contact.PhotoStorage
	now       func() time.Time
}

func NewContactService(repo contact.Repository, companies company.Repository, storage contact.PhotoStorage) *ContactService {
	return &ContactService{repo: repo, companies: companies, storage: storage, now: time.Now}
}

// resolveCompany превращает компанию из формы в связь: выбранная из
// справочника проверяется на владельца, вписанная названием находится без
// учета регистра или заводится. Возвращает название для ответа.
func (s *ContactService) resolveCompany(ctx context.Context, ownerID string, f *contact.Fields) (string, error) {
	if f.CompanyID != nil {
		co, err := s.companies.GetByID(ctx, ownerID, company.CompanyID(*f.CompanyID))
		if errors.Is(err, company.ErrNotFound) {
			return "", validation.New("company_id", "Компания не найдена")
		}
		if err != nil {
			return "", err
		}
		return co.Name, nil
	}
	if f.Company == "" {
		return "", nil
	}

	co, err := s.companies.FindByName(ctx, ownerID, f.Company)
	if errors.Is(err, company.ErrNotFound) {
		co = company.NewNamed(ownerID, f.Company)
		err = s.companies.Create(ctx, co)
		// ту же компанию только что завела параллельная форма — берем ее
		if errors.Is(err, company.ErrNameTaken) {
			co, err = s.companies.FindByName(ctx, ownerID, f.Company)
		}
	}
	if err != nil {
		return "", err
	}
	id := string(co.ID)
	f.CompanyID = &id
	return co.Name, nil
}

func (s *ContactService) Create(ctx context.Context, ownerID string, f contact.Fields) (*contact.Contact, error) {
	f.Normalize()
	if err := f.Validate(); err != nil {
		return nil, err
	}
	companyName, err := s.resolveCompany(ctx, ownerID, &f)
	if err != nil {
		return nil, err
	}
	c := contact.NewContact(ownerID, f)
	c.Company = companyName
	if err := s.schedule(c); err != nil {
		return nil, err
	}
	if err := s.repo.Create(ctx, c); err != nil {
		return nil, err
	}
	logContact("created", ownerID, c.ID)
	return c, nil
}

func (s *ContactService) GetByID(ctx context.Context, ownerID string, id contact.ContactID) (*contact.Contact, error) {
	return s.repo.GetByID(ctx, ownerID, id)
}

func (s *ContactService) List(ctx context.Context, ownerID string, f contact.Filter, p pagination.Params) (*pagination.Result[*contact.Contact], error) {
	return s.repo.List(ctx, ownerID, f, p)
}

func (s *ContactService) ListTags(ctx context.Context, ownerID string) ([]contact.TagCount, error) {
	return s.repo.ListTags(ctx, ownerID)
}

// Replace перезаписывает поля контакта формой целиком; фото не трогает.
func (s *ContactService) Replace(ctx context.Context, ownerID string, id contact.ContactID, f contact.Fields) (*contact.Contact, error) {
	f.Normalize()
	if err := f.Validate(); err != nil {
		return nil, err
	}
	c, err := s.repo.GetByID(ctx, ownerID, id)
	if err != nil {
		return nil, err
	}
	companyName, err := s.resolveCompany(ctx, ownerID, &f)
	if err != nil {
		return nil, err
	}
	c.Replace(f)
	c.Company = companyName
	if err := s.schedule(c); err != nil {
		return nil, err
	}
	if err := s.repo.Update(ctx, c); err != nil {
		return nil, err
	}
	logContact("updated", ownerID, id)
	return c, nil
}

// schedule пересчитывает напоминание о дне рождения: сменили дату, пояс или
// «за сколько дней» — сдвигается и оно.
func (s *ContactService) schedule(c *contact.Contact) error {
	next, err := c.NextBirthdayReminder(s.now())
	if err != nil {
		return err
	}
	c.BirthdayNextFireAt = next
	return nil
}

// Delete удаляет контакт и его фото. Идемпотентно. Сбой хранилища не
// ошибка запроса: контакт для пользователя уже удален.
func (s *ContactService) Delete(ctx context.Context, ownerID string, id contact.ContactID) error {
	c, err := s.repo.GetByID(ctx, ownerID, id)
	if errors.Is(err, contact.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := s.repo.Delete(ctx, ownerID, id); err != nil && !errors.Is(err, contact.ErrNotFound) {
		return err
	}
	if c.PhotoKey != nil {
		s.deleteObject(ctx, *c.PhotoKey)
	}
	logContact("deleted", ownerID, id)
	return nil
}

// SetPhoto сохраняет фото. Тип определяется по содержимому, а не по
// заголовку запроса: в хранилище не должно попасть ничего, кроме картинки.
func (s *ContactService) SetPhoto(ctx context.Context, ownerID string, id contact.ContactID, r io.Reader) (*contact.Contact, error) {
	c, err := s.repo.GetByID(ctx, ownerID, id)
	if err != nil {
		return nil, err
	}

	data, format, problem, err := readImage(r)
	if err != nil {
		return nil, err
	}
	if problem != "" {
		return nil, fmt.Errorf("%w: %s", contact.ErrBadPhoto, problem)
	}

	version := s.now().UnixMilli()
	// версия в ключе: новое фото — новый объект, а старый удаляется после
	// того, как база уже указывает на новый
	key := fmt.Sprintf("contacts/%s/%s/%d.%s", ownerID, id, version, format)
	if err := s.storage.Put(ctx, key, bytes.NewReader(data)); err != nil {
		return nil, err
	}
	if err := s.repo.SetPhoto(ctx, ownerID, id, &key, version); err != nil {
		s.deleteObject(ctx, key)
		return nil, err
	}
	if c.PhotoKey != nil {
		s.deleteObject(ctx, *c.PhotoKey)
	}

	c.PhotoKey, c.PhotoVersion = &key, version
	logContact("photo set", ownerID, id)
	return c, nil
}

// DeletePhoto убирает фото. Идемпотентно.
func (s *ContactService) DeletePhoto(ctx context.Context, ownerID string, id contact.ContactID) error {
	c, err := s.repo.GetByID(ctx, ownerID, id)
	if err != nil {
		return err
	}
	if c.PhotoKey == nil {
		return nil
	}
	if err := s.repo.SetPhoto(ctx, ownerID, id, nil, 0); err != nil {
		return err
	}
	s.deleteObject(ctx, *c.PhotoKey)
	logContact("photo deleted", ownerID, id)
	return nil
}

// Photo открывает фото на чтение; contentType — по расширению ключа,
// которое мы же и выбрали по содержимому.
func (s *ContactService) Photo(ctx context.Context, ownerID string, id contact.ContactID) (io.ReadSeekCloser, string, *contact.Contact, error) {
	c, err := s.repo.GetByID(ctx, ownerID, id)
	if err != nil {
		return nil, "", nil, err
	}
	if c.PhotoKey == nil {
		return nil, "", nil, contact.ErrNoPhoto
	}
	rc, err := s.storage.Get(ctx, *c.PhotoKey)
	if err != nil {
		return nil, "", nil, err
	}
	contentType := imageContentType(*c.PhotoKey)
	return rc, contentType, c, nil
}

// Birthdays — дни рождения в диапазоне календаря, по дате и имени.
func (s *ContactService) Birthdays(ctx context.Context, ownerID string, from, to time.Time) ([]contact.Occurrence, error) {
	contacts, err := s.repo.ListWithBirthdays(ctx, ownerID)
	if err != nil {
		return nil, err
	}
	out := make([]contact.Occurrence, 0)
	for _, c := range contacts {
		out = append(out, c.Occurrences(from, to)...)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Date != out[j].Date {
			return out[i].Date < out[j].Date
		}
		return out[i].Name < out[j].Name
	})
	return out, nil
}

func (s *ContactService) deleteObject(ctx context.Context, key string) {
	if err := s.storage.Delete(context.WithoutCancel(ctx), key); err != nil {
		log.Printf("contact photo: orphaned storage object: %v", err)
	}
}

// logContact — модифицирующие операции. Имена и номера в лог не идут.
func logContact(action, ownerID string, id contact.ContactID) {
	log.Printf("contact %s owner_id=%s contact_id=%s", action, ownerID, id)
}
