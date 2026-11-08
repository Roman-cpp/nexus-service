package service

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"io"
	"sort"
	"strings"
	"testing"

	"nexus/internal/domain/wiki"
	"nexus/pkg/validation"
)

// ── вложения в fakeWikiRepo: уникальность имени без учета регистра, как
// uq_wiki_attachments_name ──

func (r *fakeWikiRepo) ListAttachments(_ context.Context, owner string, wikiID wiki.WikiID) ([]*wiki.Attachment, error) {
	out := []*wiki.Attachment{}
	for _, a := range r.attachments {
		if a.OwnerID == owner && a.WikiID == wikiID {
			copy := *a
			out = append(out, &copy)
		}
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out, nil
}

func (r *fakeWikiRepo) GetAttachment(_ context.Context, owner string, wikiID wiki.WikiID, id wiki.AttachmentID) (*wiki.Attachment, error) {
	a, ok := r.attachments[id]
	if !ok || a.OwnerID != owner || a.WikiID != wikiID {
		return nil, wiki.ErrAttachmentNotFound
	}
	copy := *a
	return &copy, nil
}

func (r *fakeWikiRepo) attachmentNameTaken(a *wiki.Attachment) bool {
	for _, other := range r.attachments {
		if other.ID != a.ID && other.WikiID == a.WikiID && strings.EqualFold(other.Name, a.Name) {
			return true
		}
	}
	return false
}

func (r *fakeWikiRepo) CreateAttachment(_ context.Context, a *wiki.Attachment) error {
	if r.attachmentNameTaken(a) {
		return wiki.ErrAttachmentNameTaken
	}
	copy := *a
	r.attachments[a.ID] = &copy
	return nil
}

func (r *fakeWikiRepo) RenameAttachment(_ context.Context, a *wiki.Attachment) error {
	cur, ok := r.attachments[a.ID]
	if !ok {
		return wiki.ErrAttachmentNotFound
	}
	if r.attachmentNameTaken(a) {
		return wiki.ErrAttachmentNameTaken
	}
	cur.Name, cur.UpdatedAt = a.Name, a.UpdatedAt
	return nil
}

func (r *fakeWikiRepo) DeleteAttachment(_ context.Context, owner string, wikiID wiki.WikiID, id wiki.AttachmentID) error {
	a, ok := r.attachments[id]
	if !ok || a.OwnerID != owner || a.WikiID != wikiID {
		return wiki.ErrAttachmentNotFound
	}
	delete(r.attachments, id)
	return nil
}

func (r *fakeWikiRepo) AttachmentsSize(_ context.Context, owner string) (int64, error) {
	var size int64
	for _, a := range r.attachments {
		if a.OwnerID == owner {
			size += a.Size
		}
	}
	return size, nil
}

// pngBytes — настоящий PNG 2×1 нужного размера: сигнатура и IHDR, дальше
// хвост до size байт. DetectContentType смотрит только на сигнатуру.
func pngBytes(size int) []byte {
	head := []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x02\x00\x00\x00\x01\x08\x02\x00\x00\x00")
	if size < len(head) {
		size = len(head)
	}
	return append(head, bytes.Repeat([]byte{0}, size-len(head))...)
}

func newAttachmentTestService() (*WikiService, *fakeWikiRepo, *memStorage) {
	repo := newFakeWikiRepo()
	repo.wikis[testWiki] = &wiki.Wiki{ID: testWiki, OwnerID: "u", Name: "Основная"}
	storage := newMemStorage()
	return NewWikiService(repo, storage, testQuota), repo, storage
}

func mustUpload(t *testing.T, s *WikiService, name string, data []byte) *wiki.Attachment {
	t.Helper()
	a, err := s.UploadAttachment(context.Background(), "u", testWiki, name, bytes.NewReader(data))
	if err != nil {
		t.Fatalf("upload %q: %v", name, err)
	}
	return a
}

func isValidation(err error) bool {
	var v validation.Errors
	return errors.As(err, &v)
}

func TestUploadAttachment(t *testing.T) {
	s, _, storage := newAttachmentTestService()
	ctx := context.Background()

	a := mustUpload(t, s, "image.png", pngBytes(100))
	if a.Name != "image.png" || a.ContentType != "image/png" || a.Size != 100 {
		t.Fatalf("attachment = %+v", a)
	}
	if len(storage.objects[a.StorageKey]) != 100 {
		t.Error("bytes not stored")
	}

	// вставленный из буфера второй «image.png» не затирает первый
	if b := mustUpload(t, s, "Image.PNG", pngBytes(50)); b.Name != "Image (2).png" {
		t.Errorf("second name = %q, want «Image (2).png»", b.Name)
	}
	// запрещенные символы в имени — дефис, а не отказ
	if c := mustUpload(t, s, "Снимок 12:30.png", pngBytes(50)); c.Name != "Снимок 12-30.png" {
		t.Errorf("name = %q", c.Name)
	}

	svg := mustUpload(t, s, "logo.svg", []byte(`<svg xmlns="http://www.w3.org/2000/svg"></svg>`))
	if svg.ContentType != "image/svg+xml" {
		t.Errorf("svg type = %q", svg.ContentType)
	}

	bad := map[string][]byte{
		"doc.pdf":   []byte("%PDF-1.4"),
		"fake.png":  []byte("<html><script>alert(1)</script></html>"),
		"fake.svg":  []byte("<html><svg></svg></html>"),
		"empty.png": nil,
	}
	for name, data := range bad {
		if _, err := s.UploadAttachment(ctx, "u", testWiki, name, bytes.NewReader(data)); !isValidation(err) {
			t.Errorf("upload %q: err = %v, want validation", name, err)
		}
	}

	if _, err := s.UploadAttachment(ctx, "u", testWiki, "big.png", bytes.NewReader(pngBytes(wiki.MaxAttachmentBytes+1))); !errors.Is(err, wiki.ErrAttachmentTooLarge) {
		t.Errorf("too large: err = %v", err)
	}
	if _, err := s.UploadAttachment(ctx, "u", "чужая", "a.png", bytes.NewReader(pngBytes(10))); !errors.Is(err, wiki.ErrWikiNotFound) {
		t.Errorf("unknown wiki: err = %v", err)
	}
}

func TestAttachmentQuota(t *testing.T) {
	s, _, storage := newAttachmentTestService()
	ctx := context.Background()

	mustUpload(t, s, "a.png", pngBytes(testQuota-100))
	if _, err := s.UploadAttachment(ctx, "u", testWiki, "b.png", bytes.NewReader(pngBytes(101))); !errors.Is(err, wiki.ErrQuotaExceeded) {
		t.Fatalf("over quota: err = %v", err)
	}
	if len(storage.objects) != 1 {
		t.Errorf("rejected upload left objects: %d", len(storage.objects))
	}
	mustUpload(t, s, "c.png", pngBytes(100))

	q, err := s.AttachmentsQuota(ctx, "u")
	if err != nil || q.Used != testQuota || q.Limit != testQuota {
		t.Errorf("quota = %+v, %v", q, err)
	}
	// у другого пользователя своя квота
	other, _ := s.CreateWiki(ctx, "другой", wiki.WikiDTO{Name: "Его"})
	if _, err := s.UploadAttachment(ctx, "другой", other.ID, "a.png", bytes.NewReader(pngBytes(100))); err != nil {
		t.Errorf("other owner: %v", err)
	}
}

func TestRenameAttachment(t *testing.T) {
	s, _, _ := newAttachmentTestService()
	ctx := context.Background()
	a := mustUpload(t, s, "схема.png", pngBytes(10))
	mustUpload(t, s, "занято.png", pngBytes(10))
	svg := mustUpload(t, s, "logo.svg", []byte("<svg/>"))

	got, err := s.RenameAttachment(ctx, "u", testWiki, a.ID, "  Схема   сети.jpg ")
	if err != nil || got.Name != "Схема сети.jpg" {
		t.Fatalf("rename = %+v, %v", got, err)
	}
	if _, err := s.RenameAttachment(ctx, "u", testWiki, a.ID, "ЗАНЯТО.png"); !errors.Is(err, wiki.ErrAttachmentNameTaken) {
		t.Errorf("taken: err = %v", err)
	}
	for _, name := range []string{"без расширения", "файл.pdf", "a/b.png", ""} {
		if _, err := s.RenameAttachment(ctx, "u", testWiki, a.ID, name); !isValidation(err) {
			t.Errorf("rename to %q: err = %v, want validation", name, err)
		}
	}
	if _, err := s.RenameAttachment(ctx, "u", testWiki, a.ID, "схема.svg"); !isValidation(err) {
		t.Errorf("raster → svg: err = %v, want validation", err)
	}
	if _, err := s.RenameAttachment(ctx, "u", testWiki, svg.ID, "logo.png"); !isValidation(err) {
		t.Errorf("svg → raster: err = %v, want validation", err)
	}
	if _, err := s.RenameAttachment(ctx, "u", testWiki, "нет", "x.png"); !errors.Is(err, wiki.ErrAttachmentNotFound) {
		t.Errorf("missing: err = %v", err)
	}
}

func TestDeleteAttachment(t *testing.T) {
	s, repo, storage := newAttachmentTestService()
	ctx := context.Background()
	a := mustUpload(t, s, "a.png", pngBytes(10))

	if err := s.DeleteAttachment(ctx, "u", testWiki, a.ID); err != nil {
		t.Fatal(err)
	}
	if len(repo.attachments) != 0 || len(storage.objects) != 0 {
		t.Errorf("left: rows %d, objects %d", len(repo.attachments), len(storage.objects))
	}
	// повтор — не ошибка
	if err := s.DeleteAttachment(ctx, "u", testWiki, a.ID); err != nil {
		t.Errorf("repeat delete: %v", err)
	}
}

func TestAttachmentUsage(t *testing.T) {
	s, _, _ := newAttachmentTestService()
	ctx := context.Background()
	a := mustUpload(t, s, "схема.png", pngBytes(10))
	mustCreate(t, s, nil, "Сеть", "![[схема.png|300]]")
	mustCreate(t, s, nil, "Архитектура", "См. ![](_attachments/Схема.png)")
	mustCreate(t, s, nil, "Пример синтаксиса", "`![[схема.png]]`")
	mustCreate(t, s, nil, "Другое", "![[другая.png]]")

	refs, err := s.AttachmentUsage(ctx, "u", testWiki, a.ID)
	if err != nil {
		t.Fatal(err)
	}
	var titles []string
	for _, r := range refs {
		titles = append(titles, r.Title)
	}
	if strings.Join(titles, ",") != "Архитектура,Сеть" {
		t.Errorf("usage = %v", titles)
	}
}

func TestDeleteWikiRemovesAttachments(t *testing.T) {
	s, _, storage := newAttachmentTestService()
	ctx := context.Background()
	mustUpload(t, s, "a.png", pngBytes(10))
	mustUpload(t, s, "b.png", pngBytes(10))

	if err := s.DeleteWiki(ctx, "u", testWiki); err != nil {
		t.Fatal(err)
	}
	if len(storage.objects) != 0 {
		t.Errorf("objects left after wiki delete: %d", len(storage.objects))
	}
}

func TestAttachmentsArchiveRoundTrip(t *testing.T) {
	s, _, storage := newAttachmentTestService()
	ctx := context.Background()
	mustCreate(t, s, nil, "Сеть", "![[схема.png]]\n")
	png := pngBytes(64)
	mustUpload(t, s, "схема.png", png)
	mustUpload(t, s, "logo.svg", []byte("<svg/>"))

	var buf bytes.Buffer
	if err := s.WriteArchive(ctx, "u", testWiki, &buf); err != nil {
		t.Fatal(err)
	}
	names := zipNames(t, &buf)
	want := []string{".obsidian/app.json", "_attachments/logo.svg", "_attachments/схема.png", "Сеть.md"}
	sort.Strings(want)
	if strings.Join(names, "|") != strings.Join(want, "|") {
		t.Fatalf("entries = %v, want %v", names, want)
	}

	res, err := s.Import(ctx, "u", bytes.NewReader(buf.Bytes()), int64(buf.Len()), "Основная.zip", "")
	if err != nil {
		t.Fatal(err)
	}
	if res.Attachments != 2 || res.SkippedCount != 0 || res.Renamed != 0 {
		t.Fatalf("result = %+v", res)
	}
	list, _ := s.ListAttachments(ctx, "u", res.Wikis[0].ID)
	if len(list) != 2 || list[1].Name != "схема.png" || list[1].ContentType != "image/png" {
		t.Fatalf("imported attachments = %+v", list)
	}
	if !bytes.Equal(storage.objects[list[1].StorageKey], png) {
		t.Error("imported bytes differ")
	}
	// ссылка со страницы находит картинку и в новой вики
	refs, _ := s.AttachmentUsage(ctx, "u", res.Wikis[0].ID, list[1].ID)
	if len(refs) != 1 || refs[0].Title != "Сеть" {
		t.Errorf("usage after import = %+v", refs)
	}
}

func TestImportAttachmentsFromVault(t *testing.T) {
	s, _, storage := newAttachmentTestService()
	ctx := context.Background()

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	add := func(name string, data []byte) {
		w, _ := zw.Create(name)
		w.Write(data)
	}
	add("Заметки/.obsidian/app.json", []byte("{}"))
	add("Заметки/Сеть.md", []byte("![[схема.png]]"))
	add("Заметки/img/схема.png", pngBytes(40))
	add("Заметки/старое/схема.png", pngBytes(50))
	add("Заметки/фейк.png", []byte("не картинка"))
	add("Заметки/документ.pdf", []byte("%PDF"))
	add("Заметки/.trash/удалённая.png", pngBytes(20))
	zw.Close()

	res, err := s.Import(ctx, "u", bytes.NewReader(buf.Bytes()), int64(buf.Len()), "vault.zip", "")
	if err != nil {
		t.Fatal(err)
	}
	if res.Attachments != 2 || res.SkippedCount != 2 || res.Renamed != 1 {
		t.Fatalf("result = %+v", res)
	}
	list, _ := s.ListAttachments(ctx, "u", res.Wikis[0].ID)
	var names []string
	for _, a := range list {
		names = append(names, a.Name)
	}
	// по пути: img/ раньше старое/ — имя без « (2)» достается ей
	if strings.Join(names, ",") != "схема (2).png,схема.png" || list[1].Size != 40 {
		t.Errorf("attachments = %v (%+v)", names, list)
	}
	if len(storage.objects) != 2 {
		t.Errorf("objects = %d", len(storage.objects))
	}
}

func TestImportAttachmentsQuota(t *testing.T) {
	s, repo, storage := newAttachmentTestService()
	ctx := context.Background()
	mustUpload(t, s, "a.png", pngBytes(testQuota-10))

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, _ := zw.Create("Сеть.md")
	io.WriteString(w, "текст")
	w, _ = zw.Create("b.png")
	w.Write(pngBytes(100))
	zw.Close()

	if _, err := s.Import(ctx, "u", bytes.NewReader(buf.Bytes()), int64(buf.Len()), "a.zip", ""); !errors.Is(err, wiki.ErrQuotaExceeded) {
		t.Fatalf("err = %v, want quota", err)
	}
	if len(repo.wikis) != 1 || len(storage.objects) != 1 {
		t.Errorf("import over quota left wikis %d, objects %d", len(repo.wikis), len(storage.objects))
	}
}
