package service

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"io"
	"strings"
	"testing"

	"nexus/internal/domain/company"
	"nexus/internal/domain/contact"
	"nexus/pkg/validation"
)

// bookRepo — книга контактов в памяти: ровно те методы, что нужны выгрузке
// и загрузке.
type bookRepo struct {
	contact.Repository
	book       map[contact.ContactID]*contact.Contact
	foreign    map[contact.ContactID]bool
	replaceErr error
	replaced   bool
}

func (r *bookRepo) ListAll(_ context.Context, owner string) ([]*contact.Contact, error) {
	var out []*contact.Contact
	for _, c := range r.book {
		if c.OwnerID == owner {
			out = append(out, c)
		}
	}
	return out, nil
}

func (r *bookRepo) ForeignIDs(_ context.Context, _ string, ids []contact.ContactID) ([]contact.ContactID, error) {
	var out []contact.ContactID
	for _, id := range ids {
		if r.foreign[id] {
			out = append(out, id)
		}
	}
	return out, nil
}

func (r *bookRepo) ReplaceAll(_ context.Context, _ string, contacts []*contact.Contact) (contact.ReplaceStats, []string, error) {
	r.replaced = true
	if r.replaceErr != nil {
		return contact.ReplaceStats{}, nil, r.replaceErr
	}
	var stats contact.ReplaceStats
	kept := map[string]bool{}
	next := map[contact.ContactID]*contact.Contact{}
	for _, c := range contacts {
		if _, ok := r.book[c.ID]; ok {
			stats.Updated++
		} else {
			stats.Created++
		}
		if c.PhotoKey != nil {
			kept[*c.PhotoKey] = true
		}
		next[c.ID] = c
	}
	var stale []string
	for id, c := range r.book {
		if _, ok := next[id]; !ok {
			stats.Deleted++
		}
		if c.PhotoKey != nil && !kept[*c.PhotoKey] {
			stale = append(stale, *c.PhotoKey)
		}
	}
	r.book = next
	return stats, stale, nil
}

type namedCompanies struct {
	company.Repository
	byName map[string]*company.Company
}

func (r *namedCompanies) FindByName(_ context.Context, _ string, name string) (*company.Company, error) {
	if co, ok := r.byName[strings.ToLower(name)]; ok {
		return co, nil
	}
	return nil, company.ErrNotFound
}

func (r *namedCompanies) Create(_ context.Context, co *company.Company) error {
	r.byName[strings.ToLower(co.Name)] = co
	return nil
}

type memStorage struct{ objects map[string][]byte }

func (s *memStorage) Put(_ context.Context, path string, r io.Reader) error {
	b, _ := io.ReadAll(r)
	s.objects[path] = b
	return nil
}

func (s *memStorage) Get(_ context.Context, path string) (io.ReadSeekCloser, error) {
	b, ok := s.objects[path]
	if !ok {
		return nil, errors.New("no object")
	}
	return readSeekNopCloser{bytes.NewReader(b)}, nil
}

func (s *memStorage) Delete(_ context.Context, path string) error {
	delete(s.objects, path)
	return nil
}

type readSeekNopCloser struct{ *bytes.Reader }

func (readSeekNopCloser) Close() error { return nil }

func newExchange(t *testing.T) (*ContactService, *bookRepo, *memStorage) {
	t.Helper()
	repo := &bookRepo{book: map[contact.ContactID]*contact.Contact{}, foreign: map[contact.ContactID]bool{}}
	storage := &memStorage{objects: map[string][]byte{}}
	svc := NewContactService(repo, &namedCompanies{byName: map[string]*company.Company{}}, storage)
	return svc, repo, storage
}

func addContact(t *testing.T, svc *ContactService, repo *bookRepo, f contact.Fields) *contact.Contact {
	t.Helper()
	f.Normalize()
	c := contact.NewContact("u", f)
	if f.Company != "" {
		name, err := svc.resolveCompany(context.Background(), "u", &f)
		if err != nil {
			t.Fatal(err)
		}
		c.CompanyID, c.Company = f.CompanyID, name
	}
	repo.book[c.ID] = c
	return c
}

// Выгрузили, поправили книгу, загрузили выгрузку обратно — книга снова
// ровно та, что была в файле: лишнее удалено, правки откатились, id и фото
// на месте.
func TestExportImportRestoresBook(t *testing.T) {
	svc, repo, storage := newExchange(t)
	ctx := context.Background()

	anna := addContact(t, svc, repo, contact.Fields{FirstName: "Анна", Company: "Ромашка",
		Phones: []contact.Channel{{Label: "мобильный", Value: "+7 900 000-00-00"}}})
	boris := addContact(t, svc, repo, contact.Fields{FirstName: "Борис", Tags: []string{"друзья"}})
	photo := encodeImage(t, "png", 16, 16)
	storage.objects["contacts/u/old.png"] = photo
	key := "contacts/u/old.png"
	boris.PhotoKey, boris.PhotoVersion = &key, 1

	file, err := svc.Export(ctx, "u")
	if err != nil {
		t.Fatal(err)
	}

	// после выгрузки: Анну переименовали, завели Веру
	anna.FirstName = "Анна-изменённая"
	vera := addContact(t, svc, repo, contact.Fields{FirstName: "Вера"})

	stats, err := svc.Import(ctx, "u", bytes.NewReader(file), "Europe/Moscow")
	if err != nil {
		t.Fatal(err)
	}
	if stats != (contact.ReplaceStats{Updated: 2, Deleted: 1}) {
		t.Errorf("stats = %+v", stats)
	}
	if _, ok := repo.book[vera.ID]; ok {
		t.Error("контакта, которого нет в файле, быть не должно")
	}
	if got := repo.book[anna.ID]; got == nil || got.FirstName != "Анна" || got.Company != "Ромашка" {
		t.Errorf("Анна = %+v", got)
	}
	restored := repo.book[boris.ID]
	if restored == nil || restored.PhotoKey == nil {
		t.Fatal("фото Бориса потерялось")
	}
	if !bytes.Equal(storage.objects[*restored.PhotoKey], photo) {
		t.Error("фото Бориса разошлось с исходным")
	}
	if _, ok := storage.objects[key]; ok {
		t.Error("старый объект фото остался в хранилище")
	}
}

// Одна плохая карточка — книга не тронута, а ошибка называет контакт.
func TestImportRejectsWholeFile(t *testing.T) {
	svc, repo, storage := newExchange(t)
	addContact(t, svc, repo, contact.Fields{FirstName: "Анна"})

	file := "BEGIN:VCARD\nFN:Ок\nPHOTO;ENCODING=b:" + encodeBase64(encodeImage(t, "png", 8, 8)) + "\nEND:VCARD\n" +
		"BEGIN:VCARD\nFN:Плохой\nEMAIL:не-почта\nEND:VCARD\n"
	_, err := svc.Import(context.Background(), "u", strings.NewReader(file), "UTC")

	var invalid validation.Errors
	if !errors.As(err, &invalid) {
		t.Fatalf("err = %v", err)
	}
	if !strings.HasPrefix(invalid[0].Path, "contacts[1].emails") ||
		!strings.Contains(invalid[0].Message, "Контакт 2 «Плохой»") {
		t.Errorf("ошибка = %+v", invalid[0])
	}
	if repo.replaced || len(repo.book) != 1 || len(storage.objects) != 0 {
		t.Error("книгу или хранилище тронули несмотря на ошибку")
	}
}

func TestImportEmptyFile(t *testing.T) {
	svc, repo, _ := newExchange(t)
	addContact(t, svc, repo, contact.Fields{FirstName: "Анна"})
	_, err := svc.Import(context.Background(), "u", strings.NewReader("не vcard"), "UTC")
	var invalid validation.Errors
	if !errors.As(err, &invalid) || repo.replaced {
		t.Fatalf("пустой файл не должен стирать книгу: err = %v", err)
	}
}

// Чужой id и повтор id в файле получают новые id; пояс по умолчанию — из
// запроса.
func TestImportIDs(t *testing.T) {
	svc, repo, _ := newExchange(t)
	const taken = "0f8fad5b-d9cb-469f-a165-70867728950e"
	const free = "7c9e6679-7425-40de-944b-e07fc1f90ae7"
	repo.foreign[taken] = true

	file := "BEGIN:VCARD\nUID:urn:uuid:" + taken + "\nFN:Чужой\nEND:VCARD\n" +
		"BEGIN:VCARD\nUID:urn:uuid:" + free + "\nFN:Свой\nEND:VCARD\n" +
		"BEGIN:VCARD\nUID:urn:uuid:" + free + "\nFN:Повтор\nBDAY:--0308\nX-NEXUS-BIRTHDAY-REMIND:0\nEND:VCARD\n"
	stats, err := svc.Import(context.Background(), "u", strings.NewReader(file), "Asia/Tokyo")
	if err != nil {
		t.Fatal(err)
	}
	if stats.Created != 3 {
		t.Errorf("stats = %+v", stats)
	}
	if _, ok := repo.book[taken]; ok {
		t.Error("чужой id занят")
	}
	if c := repo.book[free]; c == nil || c.FirstName != "Свой" {
		t.Errorf("свободный id = %+v", c)
	}
	for _, c := range repo.book {
		if c.TimeZone != "Asia/Tokyo" {
			t.Errorf("%s: пояс = %q", c.FirstName, c.TimeZone)
		}
		if c.FirstName == "Повтор" && c.BirthdayNextFireAt == nil {
			t.Error("напоминание о дне рождения не посчитано")
		}
	}
}

// Сбой записи в базу — загруженные фото убираются из хранилища.
func TestImportCleansUpPhotos(t *testing.T) {
	svc, repo, storage := newExchange(t)
	repo.replaceErr = errors.New("db down")
	file := "BEGIN:VCARD\nFN:Анна\nPHOTO;ENCODING=b:" + encodeBase64(encodeImage(t, "png", 8, 8)) + "\nEND:VCARD\n"
	if _, err := svc.Import(context.Background(), "u", strings.NewReader(file), "UTC"); err == nil {
		t.Fatal("ожидалась ошибка")
	}
	if len(storage.objects) != 0 {
		t.Errorf("в хранилище остались объекты: %v", storage.objects)
	}
}

func encodeBase64(b []byte) string { return base64.StdEncoding.EncodeToString(b) }
