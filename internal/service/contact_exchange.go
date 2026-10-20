package service

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"strings"
	"time"

	"nexus/internal/domain/contact"
	"nexus/pkg/validation"
	"nexus/pkg/vcard"
)

/*
 * Книга контактов файлом vCard: выгрузить целиком и загрузить обратно.
 *
 * Загрузка заменяет книгу: после нее контактов ровно столько и ровно таких,
 * как в файле. Контакт из файла с тем же id, что у существующего, правится
 * на месте, а не удаляется и создается заново — итог тот же, но не рвутся
 * ссылки на него (журнал компании хранит contact_id и при удалении его
 * обнуляет), и не меняется адрес его страницы.
 *
 * Файл проверяется целиком до первой правки: в нем одна ошибка — и книга
 * остается как была. Иначе загрузка оборвалась бы на середине, и книга
 * оказалась бы ни старой, ни новой.
 */

const (
	// maxImportContacts — книга личная: десятки тысяч записей — это уже не она,
	// а ошибка в файле или чужая база.
	maxImportContacts = 5000
	// maxReportedProblems — сколько ошибок файла вернуть разом: исправлять
	// все равно по порядку, а тысяча строк ответа ничем не поможет.
	maxReportedProblems = 20
)

// Export — вся книга одним файлом vCard 4.0, с фото.
//
// Фото, которое не прочиталось из хранилища, — ошибка выгрузки, а не
// пропуск: выгрузка — это копия книги, и молча неполная копия хуже, чем
// никакой.
func (s *ContactService) Export(ctx context.Context, ownerID string) ([]byte, error) {
	contacts, err := s.repo.ListAll(ctx, ownerID)
	if err != nil {
		return nil, err
	}

	cards := make([]vcard.Card, 0, len(contacts))
	for _, c := range contacts {
		var photo *contact.Photo
		if c.PhotoKey != nil {
			data, err := s.readObject(ctx, *c.PhotoKey)
			if err != nil {
				return nil, fmt.Errorf("photo of contact %s: %w", c.ID, err)
			}
			photo = &contact.Photo{Data: data, MIME: imageContentType(*c.PhotoKey)}
		}
		cards = append(cards, contact.ToVCard(c, photo))
	}

	var buf bytes.Buffer
	if err := vcard.Write(&buf, cards); err != nil {
		return nil, err
	}
	log.Printf("contacts exported owner_id=%s count=%d", ownerID, len(contacts))
	return buf.Bytes(), nil
}

func (s *ContactService) readObject(ctx context.Context, key string) ([]byte, error) {
	rc, err := s.storage.Get(ctx, key)
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	return io.ReadAll(rc)
}

// importItem — карточка, прошедшая проверку.
type importItem struct {
	im     contact.Imported
	photo  []byte
	format string
}

// Import заменяет книгу содержимым файла vCard. defaultTZ — пояс
// напоминаний для карточек из чужих программ (обычно пояс браузера).
func (s *ContactService) Import(ctx context.Context, ownerID string, r io.Reader, defaultTZ string) (contact.ReplaceStats, error) {
	cards, err := vcard.Parse(r)
	if errors.Is(err, vcard.ErrMalformed) {
		msg := strings.TrimPrefix(err.Error(), vcard.ErrMalformed.Error()+": ")
		return contact.ReplaceStats{}, validation.New("file", "Файл не читается как vCard: "+msg)
	}
	if err != nil {
		return contact.ReplaceStats{}, err
	}
	switch {
	// пустой файл стер бы книгу целиком — так почти наверняка выбрали не тот файл
	case len(cards) == 0:
		return contact.ReplaceStats{}, validation.New("file", "В файле нет ни одного контакта")
	case len(cards) > maxImportContacts:
		return contact.ReplaceStats{}, validation.New("file",
			fmt.Sprintf("В файле больше %d контактов", maxImportContacts))
	}
	if _, err := time.LoadLocation(defaultTZ); err != nil || defaultTZ == "" || defaultTZ == "Local" {
		defaultTZ = "UTC"
	}

	items, err := checkCards(cards, defaultTZ)
	if err != nil {
		return contact.ReplaceStats{}, err
	}
	contacts, err := s.buildImported(ctx, ownerID, items)
	if err != nil {
		return contact.ReplaceStats{}, err
	}

	// фото кладутся до транзакции: хранилище в нее не входит. Не удалась
	// замена — новые объекты удаляются, и от загрузки не остается следа
	version := s.now().UnixMilli()
	var uploaded []string
	cleanup := func() {
		for _, key := range uploaded {
			s.deleteObject(ctx, key)
		}
	}
	for i, c := range contacts {
		item := items[i]
		if item.photo == nil {
			continue
		}
		key := fmt.Sprintf("contacts/%s/%s/%d.%s", ownerID, c.ID, version, item.format)
		if err := s.storage.Put(ctx, key, bytes.NewReader(item.photo)); err != nil {
			cleanup()
			return contact.ReplaceStats{}, err
		}
		uploaded = append(uploaded, key)
		c.PhotoKey, c.PhotoVersion = &key, version
	}

	stats, stale, err := s.repo.ReplaceAll(ctx, ownerID, contacts)
	if err != nil {
		cleanup()
		return contact.ReplaceStats{}, err
	}
	for _, key := range stale {
		s.deleteObject(ctx, key)
	}

	log.Printf("contacts imported owner_id=%s created=%d updated=%d deleted=%d",
		ownerID, stats.Created, stats.Updated, stats.Deleted)
	return stats, nil
}

// checkCards читает и проверяет каждую карточку теми же правилами, что и
// форму. Ошибки собираются по всем карточкам: путь — contacts[N].поле,
// текст начинается с номера и имени контакта, чтобы его можно было найти.
func checkCards(cards []vcard.Card, defaultTZ string) ([]importItem, error) {
	items := make([]importItem, len(cards))
	var problems validation.Errors
	report := func(i int, name, path, msg string) {
		if len(problems) >= maxReportedProblems {
			return
		}
		who := fmt.Sprintf("Контакт %d", i+1)
		if name != "" {
			who += " «" + name + "»"
		}
		problems = append(problems, validation.FieldError{
			Path:    fmt.Sprintf("contacts[%d]%s", i, path),
			Rule:    "import",
			Message: who + ": " + msg,
		})
	}

	for i, card := range cards {
		im, err := contact.FromVCard(card, defaultTZ)
		if errors.Is(err, contact.ErrBadCard) {
			report(i, im.Name(), "", strings.TrimPrefix(err.Error(), contact.ErrBadCard.Error()+": "))
			continue
		}
		if err != nil {
			return nil, err
		}

		im.Fields.Normalize()
		if err := im.Fields.Validate(); err != nil {
			var invalid validation.Errors
			if !errors.As(err, &invalid) {
				return nil, err
			}
			for _, fe := range invalid {
				report(i, im.Name(), "."+fe.Path, fe.Message)
			}
			continue
		}

		item := importItem{im: im}
		if im.Photo != nil {
			data, format, problem, err := readImage(bytes.NewReader(im.Photo))
			if err != nil {
				return nil, err
			}
			if problem != "" {
				report(i, im.Name(), ".photo", "фото "+problem)
				continue
			}
			item.photo, item.format = data, format
		}
		items[i] = item
	}

	if len(problems) > 0 {
		return nil, problems
	}
	return items, nil
}

// buildImported превращает проверенные карточки в контакты: id из файла
// сохраняется, если он свой или свободный; компании находятся по названию
// или заводятся; напоминания пересчитываются.
func (s *ContactService) buildImported(ctx context.Context, ownerID string, items []importItem) ([]*contact.Contact, error) {
	var wanted []contact.ContactID
	for _, item := range items {
		if item.im.ID != "" {
			wanted = append(wanted, item.im.ID)
		}
	}
	foreign := map[contact.ContactID]bool{}
	if len(wanted) > 0 {
		ids, err := s.repo.ForeignIDs(ctx, ownerID, wanted)
		if err != nil {
			return nil, err
		}
		for _, id := range ids {
			foreign[id] = true
		}
	}

	companies := map[string]companyRef{}
	used := map[contact.ContactID]bool{}
	out := make([]*contact.Contact, len(items))
	for i, item := range items {
		f := item.im.Fields
		name := ""
		if f.Company != "" {
			ref, err := s.importCompany(ctx, ownerID, f.Company, companies)
			if err != nil {
				return nil, err
			}
			f.CompanyID, name = &ref.id, ref.name
		}

		c := contact.NewContact(ownerID, f)
		c.Company = name
		// повтор id в файле — второй контакт получает свой
		if id := item.im.ID; id != "" && !foreign[id] && !used[id] {
			c.ID = id
		}
		used[c.ID] = true
		if err := s.schedule(c); err != nil {
			return nil, err
		}
		out[i] = c
	}
	return out, nil
}

// companyRef — компания контакта: id для связи, название для ответа.
type companyRef struct{ id, name string }

// importCompany — компания по названию, как у формы контакта, но с памятью
// на время загрузки: у сотни коллег одна компания, и спрашивать о ней базу
// сто раз незачем.
func (s *ContactService) importCompany(ctx context.Context, ownerID, name string, cache map[string]companyRef) (companyRef, error) {
	key := strings.ToLower(name)
	if ref, ok := cache[key]; ok {
		return ref, nil
	}
	f := contact.Fields{Company: name}
	resolved, err := s.resolveCompany(ctx, ownerID, &f)
	if err != nil {
		return companyRef{}, err
	}
	ref := companyRef{id: *f.CompanyID, name: resolved}
	cache[key] = ref
	return ref, nil
}
