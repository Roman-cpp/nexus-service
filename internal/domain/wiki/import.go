package wiki

import (
	"fmt"
	"path"
	"sort"
	"strings"
	"unicode/utf8"

	"nexus/pkg/validation"
)

// VaultFile — файл из загруженного архива. Content есть только у .md и
// картинок: остальные файлы нужны лишь затем, чтобы узнать устройство
// архива и перечислить, что не вошло.
type VaultFile struct {
	Path    string
	Content []byte
}

// ImportPage — страница, которую создаст импорт. Children — в порядке,
// в котором они встанут в дереве.
type ImportPage struct {
	Title    string
	Content  string
	Children []*ImportPage
}

// ImportAttachment — картинка из архива, которая станет вложением.
type ImportAttachment struct {
	Name        string
	ContentType string
	Data        []byte
}

// ImportWiki — одна вики из архива. Name — желаемое название; занятое
// сервис дополнит « (2)».
type ImportWiki struct {
	Name        string
	Pages       []*ImportPage
	Attachments []ImportAttachment
}

// Skipped — файл архива, который не стал страницей, и почему.
type Skipped struct {
	Path   string `json:"path"`
	Reason string `json:"reason"`
}

// ImportPlan — что создаст импорт.
type ImportPlan struct {
	Wikis   []ImportWiki
	Skipped []Skipped
	// Renamed — сколько названий пришлось поправить: в Obsidian имя файла
	// может содержать то, что вики в названии не пускает.
	Renamed int
}

// PlanImport раскладывает файлы архива по вики и страницам.
//
// Устройство архива угадывается так же, как его пишет выгрузка:
//   - .obsidian в корне — одна вики, страницы в корне архива;
//   - в корне только папки, и в каждой свой .obsidian — по вики на папку
//     (так выглядит «скачать все»);
//   - в корне одна папка без .obsidian рядом — одна вики с её названием
//     (так обычно пакуют хранилище: «Мои заметки.zip» с папкой внутри);
//   - иначе — одна вики из всего архива.
//
// fallbackName — название вики, если его не из чего взять (имя файла).
func PlanImport(files []VaultFile, fallbackName string) ImportPlan {
	var plan ImportPlan
	var kept []VaultFile
	for _, f := range files {
		p, ok := cleanPath(f.Path)
		if !ok {
			continue
		}
		f.Path = p
		kept = append(kept, f)
	}

	for _, root := range vaultRoots(kept, fallbackName) {
		wk := ImportWiki{Name: wikiNameFrom(root.name)}
		wk.Pages = buildPages(kept, root.prefix, &plan)
		wk.Attachments = collectAttachments(kept, root.prefix, &plan)
		plan.Wikis = append(plan.Wikis, wk)
	}
	sort.Slice(plan.Skipped, func(i, j int) bool { return plan.Skipped[i].Path < plan.Skipped[j].Path })
	return plan
}

type vaultRoot struct {
	prefix string // «Работа/» или «» для корня архива
	name   string
}

func vaultRoots(files []VaultFile, fallbackName string) []vaultRoot {
	topDirs := map[string]bool{}
	rootFiles := false
	marked := map[string]bool{} // папки верхнего уровня со своим .obsidian
	rootMarked := false
	for _, f := range files {
		first, rest, nested := strings.Cut(f.Path, "/")
		if !nested {
			rootFiles = true
			continue
		}
		if first == ".obsidian" {
			rootMarked = true
			continue
		}
		topDirs[first] = true
		if strings.HasPrefix(rest, ".obsidian/") {
			marked[first] = true
		}
	}

	switch {
	case rootMarked:
		return []vaultRoot{{prefix: "", name: fallbackName}}
	case !rootFiles && len(topDirs) > 0 && len(marked) == len(topDirs):
		roots := make([]vaultRoot, 0, len(topDirs))
		for dir := range topDirs {
			roots = append(roots, vaultRoot{prefix: dir + "/", name: dir})
		}
		sort.Slice(roots, func(i, j int) bool { return roots[i].name < roots[j].name })
		return roots
	case !rootFiles && len(topDirs) == 1:
		for dir := range topDirs {
			return []vaultRoot{{prefix: dir + "/", name: dir}}
		}
	}
	return []vaultRoot{{prefix: "", name: fallbackName}}
}

// buildPages строит дерево одной вики. Ключ страницы — путь без «.md»:
// у «Проекты.md» и папки «Проекты/» он один и тот же, и они склеиваются в
// одну страницу с текстом и вложенными — ровно так их пишет выгрузка.
func buildPages(files []VaultFile, prefix string, plan *ImportPlan) []*ImportPage {
	type node struct {
		page     *ImportPage
		children map[string]*node
	}
	root := &node{children: map[string]*node{}}
	ensure := func(segments []string) *node {
		cur := root
		for _, seg := range segments {
			next, ok := cur.children[seg]
			if !ok {
				next = &node{page: &ImportPage{Title: seg}, children: map[string]*node{}}
				cur.children[seg] = next
			}
			cur = next
		}
		return cur
	}

	for _, f := range files {
		if !strings.HasPrefix(f.Path, prefix) {
			continue
		}
		rel := strings.TrimPrefix(f.Path, prefix)
		if strings.HasPrefix(rel, ".obsidian/") || hasHiddenSegment(rel) {
			continue
		}
		if !strings.EqualFold(path.Ext(rel), ".md") {
			// картинки собирает collectAttachments
			if !IsImageName(rel) {
				plan.Skipped = append(plan.Skipped, Skipped{Path: f.Path, Reason: "не Markdown и не картинка"})
			}
			continue
		}
		switch {
		case !utf8.Valid(f.Content):
			plan.Skipped = append(plan.Skipped, Skipped{Path: f.Path, Reason: "текст не в UTF-8"})
			continue
		case len(f.Content) > MaxContentBytes:
			plan.Skipped = append(plan.Skipped, Skipped{Path: f.Path, Reason: "больше 1 МБ"})
			continue
		}
		n := ensure(strings.Split(strings.TrimSuffix(rel, path.Ext(rel)), "/"))
		n.page.Content = validation.StripControl(string(f.Content))
	}

	// названия правятся и разводятся уже по готовому дереву: соседи
	// известны только теперь
	var collect func(n *node) []*ImportPage
	collect = func(n *node) []*ImportPage {
		pages := make([]*ImportPage, 0, len(n.children))
		for _, child := range n.children {
			child.page.Children = collect(child)
			pages = append(pages, child.page)
		}
		// без учета регистра, а при равенстве — по исходному имени: «A» и
		// «a» иначе вставали бы в случайном порядке обхода map, и «(2)»
		// доставалось бы то одной, то другой
		sort.Slice(pages, func(i, j int) bool {
			a, b := strings.ToLower(pages[i].Title), strings.ToLower(pages[j].Title)
			if a != b {
				return a < b
			}
			return pages[i].Title < pages[j].Title
		})
		used := map[string]bool{}
		for _, p := range pages {
			title := importTitle(p.Title)
			if title != p.Title {
				plan.Renamed++
			}
			p.Title = uniqueTitle(title, used)
		}
		return pages
	}
	return collect(root)
}

// collectAttachments берёт картинки одной вики, где бы в архиве они ни
// лежали: Obsidian со «кратчайшими» ссылками находит файл по имени, и
// ![[схема.png]] из любой папки найдёт его и в вики. Совпавшие имена из
// разных папок разводятся « (2)» — ссылки по такому имени увидят первую.
func collectAttachments(files []VaultFile, prefix string, plan *ImportPlan) []ImportAttachment {
	var found []VaultFile
	for _, f := range files {
		rel, ok := strings.CutPrefix(f.Path, prefix)
		if !ok || strings.HasPrefix(rel, ".obsidian/") || hasHiddenSegment(rel) || !IsImageName(rel) {
			continue
		}
		found = append(found, f)
	}
	// по пути: какая из одноимённых получит имя без « (2)», не должно
	// зависеть от порядка файлов в ZIP
	sort.Slice(found, func(i, j int) bool { return found[i].Path < found[j].Path })

	taken := map[string]bool{}
	var out []ImportAttachment
	for _, f := range found {
		contentType := SniffImage(f.Path, f.Content)
		switch {
		case len(f.Content) > MaxAttachmentBytes:
			plan.Skipped = append(plan.Skipped, Skipped{Path: f.Path, Reason: fmt.Sprintf("картинка больше %d МБ", MaxAttachmentBytes>>20)})
			continue
		case contentType == "":
			plan.Skipped = append(plan.Skipped, Skipped{Path: f.Path, Reason: "содержимое — не картинка"})
			continue
		}
		name := AttachmentName(path.Base(f.Path))
		if unique := UniqueAttachmentName(name, taken); !strings.EqualFold(unique, path.Base(f.Path)) {
			plan.Renamed++
			name = unique
		}
		taken[strings.ToLower(name)] = true
		out = append(out, ImportAttachment{Name: name, ContentType: contentType, Data: f.Content})
	}
	return out
}

// CountAttachments — сколько картинок во всех вики плана и сколько в них байт.
func (p ImportPlan) CountAttachments() (count int, size int64) {
	for _, w := range p.Wikis {
		for _, a := range w.Attachments {
			count++
			size += int64(len(a.Data))
		}
	}
	return count, size
}

// importTitle приводит имя файла к названию, которое вики примет: то, что
// запрещено, заменяется дефисом, а не выбрасывает страницу целиком.
func importTitle(name string) string {
	title := strings.Map(func(r rune) rune {
		if strings.ContainsRune(forbiddenTitleChars, r) {
			return '-'
		}
		return r
	}, name)
	title = NormalizeTitle(title)
	title = strings.TrimLeft(title, ". ")
	if utf8.RuneCountInString(title) > MaxTitleLen {
		title = string([]rune(title)[:MaxTitleLen])
	}
	if title == "" {
		title = "Без названия"
	}
	return title
}

// uniqueTitle разводит совпавшие без учёта регистра названия соседей:
// «Заметки», «Заметки (2)». В архиве с Linux «a.md» и «A.md» — разные
// файлы, а в вики — одно имя.
func uniqueTitle(title string, used map[string]bool) string {
	candidate := title
	for n := 2; used[strings.ToLower(candidate)]; n++ {
		suffix := fmt.Sprintf(" (%d)", n)
		base := []rune(title)
		if len(base)+utf8.RuneCountInString(suffix) > MaxTitleLen {
			base = base[:MaxTitleLen-utf8.RuneCountInString(suffix)]
		}
		candidate = string(base) + suffix
	}
	used[strings.ToLower(candidate)] = true
	return candidate
}

// cleanPath приводит путь из архива к виду «a/b.md» и отбрасывает то, что
// страницей быть не может: папки, служебное macOS, выход наверх.
func cleanPath(p string) (string, bool) {
	p = strings.ReplaceAll(p, `\`, "/")
	p = strings.TrimLeft(p, "/")
	p = strings.TrimPrefix(p, "./")
	if p == "" || strings.HasSuffix(p, "/") || strings.HasPrefix(p, "__MACOSX/") {
		return "", false
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == ".." || seg == "" {
			return "", false
		}
	}
	return p, true
}

// hasHiddenSegment: файлы и папки с точкой в начале Obsidian не показывает
// (.trash, .git, .DS_Store) — и импорт их не берёт.
func hasHiddenSegment(p string) bool {
	for _, seg := range strings.Split(p, "/") {
		if strings.HasPrefix(seg, ".") {
			return true
		}
	}
	return false
}

// CountPages — сколько страниц во всех вики плана.
func (p ImportPlan) CountPages() int {
	var count func(pages []*ImportPage) int
	count = func(pages []*ImportPage) int {
		n := len(pages)
		for _, pg := range pages {
			n += count(pg.Children)
		}
		return n
	}
	total := 0
	for _, w := range p.Wikis {
		total += count(w.Pages)
	}
	return total
}

// ArchiveName — название вики из имени файла архива: без «.zip» и без
// даты, которую дописывает выгрузка («Работа-2026-10-17.zip» → «Работа»).
func ArchiveName(fileName string) string {
	name := strings.TrimSuffix(path.Base(strings.ReplaceAll(fileName, `\`, "/")), path.Ext(fileName))
	if len(name) > 11 && name[len(name)-11] == '-' && isDate(name[len(name)-10:]) {
		name = name[:len(name)-11]
	}
	return wikiNameFrom(name)
}

// wikiNameFrom — название вики из имени папки или файла по тем же правилам,
// что у страниц, но со своим пределом длины.
func wikiNameFrom(name string) string {
	name = importTitle(name)
	if utf8.RuneCountInString(name) > MaxWikiNameLen {
		name = strings.TrimSpace(string([]rune(name)[:MaxWikiNameLen]))
	}
	return name
}

// FreeWikiName — base, а если он занят (taken — названия в нижнем регистре),
// то «base (2)», «base (3)»…
func FreeWikiName(base string, taken map[string]bool) string {
	candidate := base
	for n := 2; taken[strings.ToLower(candidate)]; n++ {
		suffix := fmt.Sprintf(" (%d)", n)
		runes := []rune(base)
		if len(runes)+utf8.RuneCountInString(suffix) > MaxWikiNameLen {
			runes = runes[:MaxWikiNameLen-utf8.RuneCountInString(suffix)]
		}
		candidate = string(runes) + suffix
	}
	return candidate
}

func isDate(s string) bool {
	if len(s) != 10 || s[4] != '-' || s[7] != '-' {
		return false
	}
	for i, c := range s {
		if i != 4 && i != 7 && (c < '0' || c > '9') {
			return false
		}
	}
	return true
}
