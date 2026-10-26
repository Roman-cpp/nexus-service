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

// fakeWikiRepo держит страницы одного владельца в памяти и повторяет
// поведение базы, на которое опирается сервис: уникальность названия среди
// соседей и проверку версии в Update.
type fakeWikiRepo struct {
	wikis       map[wiki.WikiID]*wiki.Wiki
	pages       map[wiki.PageID]*wiki.Page
	attachments map[wiki.AttachmentID]*wiki.Attachment
}

func newFakeWikiRepo() *fakeWikiRepo {
	return &fakeWikiRepo{
		wikis:       map[wiki.WikiID]*wiki.Wiki{},
		pages:       map[wiki.PageID]*wiki.Page{},
		attachments: map[wiki.AttachmentID]*wiki.Attachment{},
	}
}

func (r *fakeWikiRepo) ListWikis(_ context.Context, owner string) ([]*wiki.Wiki, error) {
	out := []*wiki.Wiki{}
	for _, w := range r.wikis {
		if w.OwnerID == owner {
			out = append(out, w)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

func (r *fakeWikiRepo) GetWiki(_ context.Context, owner string, id wiki.WikiID) (*wiki.Wiki, error) {
	w, ok := r.wikis[id]
	if !ok || w.OwnerID != owner {
		return nil, wiki.ErrWikiNotFound
	}
	copy := *w
	return &copy, nil
}

func (r *fakeWikiRepo) wikiNameTaken(w *wiki.Wiki) bool {
	for _, other := range r.wikis {
		if other.ID != w.ID && other.OwnerID == w.OwnerID && strings.EqualFold(other.Name, w.Name) {
			return true
		}
	}
	return false
}

func (r *fakeWikiRepo) CreateWiki(_ context.Context, w *wiki.Wiki) error {
	if r.wikiNameTaken(w) {
		return wiki.ErrWikiNameTaken
	}
	copy := *w
	r.wikis[w.ID] = &copy
	return nil
}

func (r *fakeWikiRepo) UpdateWiki(_ context.Context, w *wiki.Wiki) error {
	if r.wikiNameTaken(w) {
		return wiki.ErrWikiNameTaken
	}
	copy := *w
	r.wikis[w.ID] = &copy
	return nil
}

func (r *fakeWikiRepo) DeleteWiki(_ context.Context, owner string, id wiki.WikiID) error {
	if w, ok := r.wikis[id]; !ok || w.OwnerID != owner {
		return wiki.ErrWikiNotFound
	}
	delete(r.wikis, id)
	for pid, p := range r.pages {
		if p.WikiID == id {
			delete(r.pages, pid)
		}
	}
	for aid, a := range r.attachments {
		if a.WikiID == id {
			delete(r.attachments, aid)
		}
	}
	return nil
}

func (r *fakeWikiRepo) ImportWikis(ctx context.Context, wikis []wiki.ImportedWiki) error {
	for _, iw := range wikis {
		if err := r.CreateWiki(ctx, iw.Wiki); err != nil {
			return err
		}
		for _, p := range iw.Pages {
			if err := r.Create(ctx, p); err != nil {
				return err
			}
		}
		for _, a := range iw.Attachments {
			if err := r.CreateAttachment(ctx, a); err != nil {
				return err
			}
		}
	}
	return nil
}

func (r *fakeWikiRepo) Tree(_ context.Context, owner string, wikiID wiki.WikiID) ([]wiki.Node, error) {
	nodes := []wiki.Node{}
	for _, p := range r.pages {
		if p.OwnerID == owner && p.WikiID == wikiID {
			nodes = append(nodes, wiki.Node{ID: p.ID, ParentID: p.ParentID, Title: p.Title, Position: p.Position, UpdatedAt: p.UpdatedAt})
		}
	}
	return nodes, nil
}

func (r *fakeWikiRepo) GetByID(_ context.Context, owner string, id wiki.PageID) (*wiki.Page, error) {
	p, ok := r.pages[id]
	if !ok || p.OwnerID != owner {
		return nil, wiki.ErrNotFound
	}
	copy := *p
	return &copy, nil
}

func (r *fakeWikiRepo) titleTaken(p *wiki.Page, parent *wiki.PageID) bool {
	for _, other := range r.pages {
		if other.ID != p.ID && other.WikiID == p.WikiID &&
			parentOf(other.ParentID) == parentOf(parent) && strings.EqualFold(other.Title, p.Title) {
			return true
		}
	}
	return false
}

func (r *fakeWikiRepo) Create(_ context.Context, p *wiki.Page) error {
	if r.titleTaken(p, p.ParentID) {
		return wiki.ErrTitleTaken
	}
	copy := *p
	r.pages[p.ID] = &copy
	return nil
}

func (r *fakeWikiRepo) Update(_ context.Context, p *wiki.Page, expected int) error {
	cur, ok := r.pages[p.ID]
	if !ok {
		return wiki.ErrNotFound
	}
	if cur.Version != expected {
		return wiki.ErrVersionConflict
	}
	if r.titleTaken(p, cur.ParentID) {
		return wiki.ErrTitleTaken
	}
	cur.Title, cur.Content, cur.Version, cur.UpdatedAt = p.Title, p.Content, p.Version, p.UpdatedAt
	return nil
}

func (r *fakeWikiRepo) Move(_ context.Context, _ string, id wiki.PageID, parent *wiki.PageID, order []wiki.PageID) error {
	p := r.pages[id]
	if r.titleTaken(p, parent) {
		return wiki.ErrTitleTaken
	}
	p.ParentID = parent
	for i, pid := range order {
		r.pages[pid].Position = i
	}
	return nil
}

func (r *fakeWikiRepo) Delete(_ context.Context, owner string, id wiki.PageID) error {
	if p, ok := r.pages[id]; !ok || p.OwnerID != owner {
		return wiki.ErrNotFound
	}
	var drop func(wiki.PageID)
	drop = func(id wiki.PageID) {
		delete(r.pages, id)
		for _, p := range r.pages {
			if p.ParentID != nil && *p.ParentID == id {
				drop(p.ID)
			}
		}
	}
	drop(id)
	return nil
}

func (r *fakeWikiRepo) EachContent(_ context.Context, owner string, wikiID wiki.WikiID, fn func(wiki.PageID, string) error) error {
	for _, p := range r.pages {
		if p.OwnerID == owner && p.WikiID == wikiID {
			if err := fn(p.ID, p.Content); err != nil {
				return err
			}
		}
	}
	return nil
}

// testWiki — id вики, в которой работают тесты страниц.
const testWiki wiki.WikiID = "w1"

func newTestWikiService() *WikiService {
	repo := newFakeWikiRepo()
	repo.wikis[testWiki] = &wiki.Wiki{ID: testWiki, OwnerID: "u", Name: "Основная"}
	return NewWikiService(repo, newMemStorage(), testQuota)
}

// testQuota — квота вложений в тестах.
const testQuota = 1 << 20

func newMemStorage() *memStorage { return &memStorage{objects: map[string][]byte{}} }

func mustCreate(t *testing.T, s *WikiService, parent *wiki.PageID, title, content string) *wiki.Page {
	t.Helper()
	p, err := s.Create(context.Background(), "u", testWiki, wiki.CreateDTO{ParentID: parent, Title: title, Content: content})
	if err != nil {
		t.Fatalf("create %q: %v", title, err)
	}
	return p
}

func ptr[T any](v T) *T { return &v }

func childTitles(t *testing.T, s *WikiService, parent *wiki.PageID) []string {
	t.Helper()
	nodes, _ := s.Tree(context.Background(), "u", testWiki)
	var out []string
	for _, n := range wiki.Children(nodes)[parentOf(parent)] {
		out = append(out, n.Title)
	}
	return out
}

func TestWikiCreate(t *testing.T) {
	s := newTestWikiService()
	ctx := context.Background()

	first := mustCreate(t, s, nil, "  Первая ", "")
	second := mustCreate(t, s, nil, "Вторая", "")
	if first.Title != "Первая" {
		t.Errorf("title not normalized: %q", first.Title)
	}
	if second.Position <= first.Position {
		t.Errorf("new page must go last: %d after %d", second.Position, first.Position)
	}

	if _, err := s.Create(ctx, "u", testWiki, wiki.CreateDTO{Title: "первая"}); !errors.Is(err, wiki.ErrTitleTaken) {
		t.Errorf("duplicate title (case-insensitive): %v, want ErrTitleTaken", err)
	}
	// то же название у другого родителя — можно
	mustCreate(t, s, &first.ID, "Вторая", "")

	if _, err := s.Create(ctx, "u", testWiki, wiki.CreateDTO{Title: "x", ParentID: ptr(wiki.PageID("нет"))}); !errors.Is(err, wiki.ErrNotFound) {
		t.Errorf("missing parent: %v, want ErrNotFound", err)
	}
	if _, err := s.Create(ctx, "чужой", testWiki, wiki.CreateDTO{Title: "x", ParentID: &first.ID}); !errors.Is(err, wiki.ErrWikiNotFound) {
		t.Errorf("foreign wiki: %v, want ErrWikiNotFound", err)
	}

	// плохое название и слишком большой текст — обе ошибки разом
	_, err := s.Create(ctx, "u", testWiki, wiki.CreateDTO{Title: "a/b", Content: strings.Repeat("я", wiki.MaxContentBytes)})
	var fields validation.Errors
	if !errors.As(err, &fields) || len(fields) != 2 {
		t.Errorf("want 2 field errors, got %v", err)
	}
}

func TestWikiUpdateVersion(t *testing.T) {
	s := newTestWikiService()
	ctx := context.Background()
	p := mustCreate(t, s, nil, "Страница", "старый текст")

	updated, err := s.Update(ctx, "u", testWiki, p.ID, wiki.UpdateDTO{Version: 1, Content: ptr("новый текст")})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Version != 2 || updated.Content != "новый текст" {
		t.Errorf("got version %d, content %q", updated.Version, updated.Content)
	}

	// правка со второго устройства, открытого на версии 1
	if _, err := s.Update(ctx, "u", testWiki, p.ID, wiki.UpdateDTO{Version: 1, Content: ptr("затираю")}); !errors.Is(err, wiki.ErrVersionConflict) {
		t.Errorf("stale version: %v, want ErrVersionConflict", err)
	}

	// сохранили, ничего не изменив, — версия не растет
	same, err := s.Update(ctx, "u", testWiki, p.ID, wiki.UpdateDTO{Version: 2, Content: ptr("новый текст")})
	if err != nil || same.Version != 2 {
		t.Errorf("no-op update: version %d, err %v; want 2, nil", same.Version, err)
	}

	if _, err := s.Update(ctx, "u", testWiki, p.ID, wiki.UpdateDTO{Content: ptr("x")}); err == nil {
		t.Error("missing version: want validation error")
	}
}

func TestWikiMove(t *testing.T) {
	s := newTestWikiService()
	ctx := context.Background()
	a := mustCreate(t, s, nil, "A", "")
	b := mustCreate(t, s, nil, "B", "")
	c := mustCreate(t, s, nil, "C", "")
	child := mustCreate(t, s, &a.ID, "Вложенная", "")

	if _, err := s.Move(ctx, "u", testWiki, c.ID, wiki.MoveDTO{Position: 0}); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(childTitles(t, s, nil), ","); got != "C,A,B" {
		t.Errorf("reorder in root: %s, want C,A,B", got)
	}

	if _, err := s.Move(ctx, "u", testWiki, b.ID, wiki.MoveDTO{ParentID: &a.ID, Position: 0}); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(childTitles(t, s, &a.ID), ","); got != "B,Вложенная" {
		t.Errorf("into A: %s, want B,Вложенная", got)
	}

	if _, err := s.Move(ctx, "u", testWiki, a.ID, wiki.MoveDTO{ParentID: &child.ID}); !errors.Is(err, wiki.ErrCyclicParent) {
		t.Errorf("into own child: %v, want ErrCyclicParent", err)
	}

	// перенос к соседу с тем же названием
	mustCreate(t, s, nil, "Вложенная", "")
	if _, err := s.Move(ctx, "u", testWiki, child.ID, wiki.MoveDTO{Position: 0}); !errors.Is(err, wiki.ErrTitleTaken) {
		t.Errorf("title clash on move: %v, want ErrTitleTaken", err)
	}
}

func TestWikiDelete(t *testing.T) {
	s := newTestWikiService()
	ctx := context.Background()
	parent := mustCreate(t, s, nil, "Родитель", "")
	mustCreate(t, s, &parent.ID, "Ребенок", "")

	if err := s.Delete(ctx, "u", testWiki, parent.ID, false); !errors.Is(err, wiki.ErrHasChildren) {
		t.Errorf("delete with children: %v, want ErrHasChildren", err)
	}
	if err := s.Delete(ctx, "u", testWiki, parent.ID, true); err != nil {
		t.Fatal(err)
	}
	if nodes, _ := s.Tree(ctx, "u", testWiki); len(nodes) != 0 {
		t.Errorf("subtree left: %v", nodes)
	}
	// повторное удаление — не ошибка
	if err := s.Delete(ctx, "u", testWiki, parent.ID, true); err != nil {
		t.Errorf("repeat delete: %v", err)
	}
}

func TestWikiArchive(t *testing.T) {
	s := newTestWikiService()
	projects := mustCreate(t, s, nil, "Проекты", "# Проекты\n\nСм. [[Nexus]].\n")
	mustCreate(t, s, &projects.ID, "Nexus", "Текст ==как есть==")
	mustCreate(t, s, nil, "Пустая", "")

	var buf bytes.Buffer
	if err := s.WriteArchive(context.Background(), "u", testWiki, &buf); err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatal(err)
	}

	files := map[string]string{}
	for _, f := range zr.File {
		rc, _ := f.Open()
		b, _ := io.ReadAll(rc)
		rc.Close()
		files[f.Name] = string(b)
	}

	var names []string
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	want := []string{".obsidian/app.json", "Проекты.md", "Проекты/Nexus.md", "Пустая.md"}
	sort.Strings(want)
	if strings.Join(names, "|") != strings.Join(want, "|") {
		t.Fatalf("entries = %v, want %v", names, want)
	}

	// текст — байт в байт
	if got := files["Проекты/Nexus.md"]; got != "Текст ==как есть==" {
		t.Errorf("content changed: %q", got)
	}
	if !strings.Contains(files[".obsidian/app.json"], `"attachmentFolderPath": "_attachments"`) {
		t.Errorf("app.json: %s", files[".obsidian/app.json"])
	}
}

func zipNames(t *testing.T, buf *bytes.Buffer) []string {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range zr.File {
		names = append(names, f.Name)
	}
	sort.Strings(names)
	return names
}

func TestWikis(t *testing.T) {
	s := NewWikiService(newFakeWikiRepo(), newMemStorage(), testQuota)
	ctx := context.Background()

	work, err := s.CreateWiki(ctx, "u", wiki.WikiDTO{Name: "  Работа ", Description: "Проекты и заметки"})
	if err != nil {
		t.Fatal(err)
	}
	if work.Name != "Работа" {
		t.Errorf("name not normalized: %q", work.Name)
	}
	home, err := s.CreateWiki(ctx, "u", wiki.WikiDTO{Name: "Дом"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateWiki(ctx, "u", wiki.WikiDTO{Name: "работа"}); !errors.Is(err, wiki.ErrWikiNameTaken) {
		t.Errorf("duplicate wiki name: %v, want ErrWikiNameTaken", err)
	}
	if _, err := s.CreateWiki(ctx, "u", wiki.WikiDTO{Name: "a/b"}); err == nil {
		t.Error("slash in wiki name: want validation error")
	}
	// у другого пользователя — свое пространство имен
	if _, err := s.CreateWiki(ctx, "другой", wiki.WikiDTO{Name: "Работа"}); err != nil {
		t.Errorf("same name, other owner: %v", err)
	}

	// одинаковые названия страниц в разных вики — можно
	inWork, err := s.Create(ctx, "u", work.ID, wiki.CreateDTO{Title: "Заметки", Content: "работа"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Create(ctx, "u", home.ID, wiki.CreateDTO{Title: "Заметки", Content: "дом"}); err != nil {
		t.Errorf("same title in other wiki: %v", err)
	}

	// страница по адресу чужой вики — не найдена
	if _, err := s.GetByID(ctx, "u", home.ID, inWork.ID); !errors.Is(err, wiki.ErrNotFound) {
		t.Errorf("page via other wiki: %v, want ErrNotFound", err)
	}
	if _, err := s.Update(ctx, "u", home.ID, inWork.ID, wiki.UpdateDTO{Version: 1, Content: ptr("x")}); !errors.Is(err, wiki.ErrNotFound) {
		t.Errorf("update via other wiki: %v, want ErrNotFound", err)
	}
	// родитель из другой вики не годится
	if _, err := s.Create(ctx, "u", home.ID, wiki.CreateDTO{Title: "x", ParentID: &inWork.ID}); !errors.Is(err, wiki.ErrNotFound) {
		t.Errorf("parent from other wiki: %v, want ErrNotFound", err)
	}
	// удаление по адресу чужой вики ничего не трогает
	if err := s.Delete(ctx, "u", home.ID, inWork.ID, true); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetByID(ctx, "u", work.ID, inWork.ID); err != nil {
		t.Errorf("page deleted via other wiki: %v", err)
	}

	renamed, err := s.UpdateWiki(ctx, "u", home.ID, wiki.WikiUpdateDTO{Name: ptr("Дом и семья")})
	if err != nil || renamed.Name != "Дом и семья" {
		t.Errorf("rename wiki: %v, %+v", err, renamed)
	}
	if _, err := s.UpdateWiki(ctx, "u", home.ID, wiki.WikiUpdateDTO{Name: ptr("РАБОТА")}); !errors.Is(err, wiki.ErrWikiNameTaken) {
		t.Errorf("rename into taken: %v, want ErrWikiNameTaken", err)
	}

	// общий архив — папка на вики, у каждой свой .obsidian
	var buf bytes.Buffer
	if err := s.WriteAllArchive(ctx, "u", &buf); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"Дом и семья/.obsidian/app.json", "Дом и семья/Заметки.md",
		"Работа/.obsidian/app.json", "Работа/Заметки.md",
	}
	sort.Strings(want)
	if got := zipNames(t, &buf); strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("all archive = %v, want %v", got, want)
	}

	// удаление вики — со всеми страницами
	if err := s.DeleteWiki(ctx, "u", work.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Tree(ctx, "u", work.ID); !errors.Is(err, wiki.ErrWikiNotFound) {
		t.Errorf("tree of deleted wiki: %v, want ErrWikiNotFound", err)
	}
	if err := s.DeleteWiki(ctx, "u", work.ID); err != nil {
		t.Errorf("repeat delete wiki: %v", err)
	}
}

// treeDump — дерево вики строкой «Проекты{Nexus{},Планы{}},Дом{}» с текстами
// по пути: так проще сравнить вики до выгрузки и после загрузки.
func treeDump(t *testing.T, s *WikiService, wikiID wiki.WikiID) (string, map[string]string) {
	t.Helper()
	ctx := context.Background()
	nodes, err := s.Tree(ctx, "u", wikiID)
	if err != nil {
		t.Fatal(err)
	}
	children := wiki.Children(nodes)
	texts := map[string]string{}
	var walk func(parent wiki.PageID, prefix string) string
	walk = func(parent wiki.PageID, prefix string) string {
		var parts []string
		for _, n := range children[parent] {
			p, _ := s.GetByID(ctx, "u", wikiID, n.ID)
			texts[prefix+n.Title] = p.Content
			parts = append(parts, n.Title+"{"+walk(n.ID, prefix+n.Title+"/")+"}")
		}
		// порядок соседей архив не хранит (в Obsidian его нет — только
		// файлы), поэтому структура сравнивается без него
		sort.Strings(parts)
		return strings.Join(parts, ",")
	}
	return walk("", ""), texts
}

func TestWikiImportRoundTrip(t *testing.T) {
	s := newTestWikiService()
	ctx := context.Background()
	projects := mustCreate(t, s, nil, "Проекты", "# Проекты\n\nСм. [[Nexus]].\n")
	mustCreate(t, s, &projects.ID, "Nexus", "Текст ==как есть==\n")
	mustCreate(t, s, &projects.ID, "Планы", "")
	mustCreate(t, s, nil, "Заметки по Go", "```go\nfunc main() {}\n```\n")

	var buf bytes.Buffer
	if err := s.WriteArchive(ctx, "u", testWiki, &buf); err != nil {
		t.Fatal(err)
	}
	res, err := s.Import(ctx, "u", bytes.NewReader(buf.Bytes()), int64(buf.Len()), "Основная-2026-10-17.zip", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Wikis) != 1 || res.Pages != 4 || res.SkippedCount != 0 || res.Renamed != 0 {
		t.Fatalf("result = %+v", res)
	}
	// без пропущенных — пустой список, а не nil: в JSON он уходит как []
	if res.Skipped == nil {
		t.Error("skipped must be empty slice, not nil")
	}
	// «Основная» уже есть — новая получает « (2)»
	if got := res.Wikis[0].Name; got != "Основная (2)" {
		t.Errorf("imported wiki name = %q", got)
	}

	wantTree, wantTexts := treeDump(t, s, testWiki)
	gotTree, gotTexts := treeDump(t, s, res.Wikis[0].ID)
	if gotTree != wantTree {
		t.Errorf("tree: got %s, want %s", gotTree, wantTree)
	}
	for path, text := range wantTexts {
		if gotTexts[path] != text {
			t.Errorf("%s: got %q, want %q", path, gotTexts[path], text)
		}
	}

	// после загрузки соседи — по алфавиту, как их показывает Obsidian
	nodes, _ := s.Tree(ctx, "u", res.Wikis[0].ID)
	var root []string
	for _, n := range wiki.Children(nodes)[""] {
		root = append(root, n.Title)
	}
	if strings.Join(root, ",") != "Заметки по Go,Проекты" {
		t.Errorf("imported root order = %v, want alphabetical", root)
	}
}

func TestWikiImportAll(t *testing.T) {
	s := NewWikiService(newFakeWikiRepo(), newMemStorage(), testQuota)
	ctx := context.Background()
	work, _ := s.CreateWiki(ctx, "u", wiki.WikiDTO{Name: "Работа"})
	home, _ := s.CreateWiki(ctx, "u", wiki.WikiDTO{Name: "Дом"})
	s.Create(ctx, "u", work.ID, wiki.CreateDTO{Title: "Задачи", Content: "работа"})
	s.Create(ctx, "u", home.ID, wiki.CreateDTO{Title: "Рецепты", Content: "дом"})

	var buf bytes.Buffer
	if err := s.WriteAllArchive(ctx, "u", &buf); err != nil {
		t.Fatal(err)
	}
	// загружает другой пользователь — названия свободны
	res, err := s.Import(ctx, "другой", bytes.NewReader(buf.Bytes()), int64(buf.Len()), "wiki-2026-10-17.zip", "Игнорируется")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, w := range res.Wikis {
		names = append(names, w.Name)
	}
	if strings.Join(names, ",") != "Дом,Работа" {
		t.Errorf("wikis = %v, want [Дом Работа] (name ignored for several)", names)
	}
}

func zipOf(t *testing.T, files map[string]string) *bytes.Reader {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		io.WriteString(w, body)
	}
	zw.Close()
	return bytes.NewReader(buf.Bytes())
}

func TestWikiImportErrors(t *testing.T) {
	s := NewWikiService(newFakeWikiRepo(), newMemStorage(), testQuota)
	ctx := context.Background()

	notZip := bytes.NewReader([]byte("не архив"))
	if _, err := s.Import(ctx, "u", notZip, notZip.Size(), "a.zip", ""); err == nil {
		t.Error("not a zip: want error")
	}
	noMD := zipOf(t, map[string]string{"img.png": "x"})
	if _, err := s.Import(ctx, "u", noMD, noMD.Size(), "a.zip", ""); err == nil {
		t.Error("no markdown: want error")
	}
	ok := zipOf(t, map[string]string{"a.md": "x"})
	if _, err := s.Import(ctx, "u", ok, ok.Size(), "a.zip", "плохое/имя"); err == nil {
		t.Error("bad name: want error")
	}
}
