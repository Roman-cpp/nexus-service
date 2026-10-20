package wiki

import (
	"reflect"
	"strings"
	"testing"
)

func id(s string) *PageID { p := PageID(s); return &p }

func TestNormalizeTitle(t *testing.T) {
	tests := map[string]string{
		"  Обзор  ":         "Обзор",
		"Два\nслова":        "Два слова",
		"Много \t пробелов": "Много пробелов",
		"Нуль\x00байт":      "Нульбайт",
	}
	for in, want := range tests {
		if got := NormalizeTitle(in); got != want {
			t.Errorf("NormalizeTitle(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestValidateTitle(t *testing.T) {
	valid := []string{"Обзор", "Nexus 2.0", "Планы на 2026-10", "C++ и Go", "a.b"}
	for _, title := range valid {
		if err := ValidateTitle(title); err != nil {
			t.Errorf("ValidateTitle(%q) = %v, want ok", title, err)
		}
	}

	invalid := []string{"", ".obsidian", ".скрытая", strings.Repeat("я", MaxTitleLen+1)}
	for _, c := range forbiddenTitleChars {
		invalid = append(invalid, "до"+string(c)+"после")
	}
	for _, title := range invalid {
		if err := ValidateTitle(title); err == nil {
			t.Errorf("ValidateTitle(%q) = ok, want error", title)
		}
	}

	// предел — в символах, а не в байтах: 200 кириллических букв — это 400 байт
	if err := ValidateTitle(strings.Repeat("я", MaxTitleLen)); err != nil {
		t.Errorf("200 Cyrillic chars: %v", err)
	}
}

func TestValidateContent(t *testing.T) {
	if err := ValidateContent(strings.Repeat("a", MaxContentBytes)); err != nil {
		t.Errorf("exactly at limit: %v", err)
	}
	if err := ValidateContent(strings.Repeat("a", MaxContentBytes+1)); err == nil {
		t.Error("over limit: want error")
	}
}

func TestChildrenOrder(t *testing.T) {
	nodes := []Node{
		{ID: "b", Title: "Б", Position: 1},
		{ID: "a2", Title: "я", Position: 0},
		{ID: "a1", Title: "А", Position: 0},
		{ID: "c", ParentID: id("b"), Title: "В"},
	}
	got := Children(nodes)
	var root []PageID
	for _, n := range got[""] {
		root = append(root, n.ID)
	}
	// при равной позиции — по названию без учета регистра
	if want := []PageID{"a1", "a2", "b"}; !reflect.DeepEqual(root, want) {
		t.Errorf("root = %v, want %v", root, want)
	}
	if len(got["b"]) != 1 || got["b"][0].ID != "c" {
		t.Errorf("children of b = %v", got["b"])
	}
}

func TestIsInside(t *testing.T) {
	// a → b → c, d отдельно
	nodes := []Node{
		{ID: "a"},
		{ID: "b", ParentID: id("a")},
		{ID: "c", ParentID: id("b")},
		{ID: "d"},
	}
	tests := []struct {
		target *PageID
		page   PageID
		want   bool
	}{
		{nil, "a", false},     // в корень можно всегда
		{id("a"), "a", true},  // в саму себя
		{id("c"), "a", true},  // во внука
		{id("d"), "a", false}, // в соседнюю ветку
		{id("a"), "c", false}, // наверх, к предку
	}
	for _, tt := range tests {
		if got := IsInside(nodes, tt.target, tt.page); got != tt.want {
			t.Errorf("IsInside(%v, %s) = %v, want %v", tt.target, tt.page, got, tt.want)
		}
	}

	// кольцо в испорченных данных не вешает обход
	loop := []Node{{ID: "x", ParentID: id("y")}, {ID: "y", ParentID: id("x")}}
	if !IsInside(loop, id("x"), "z") {
		t.Error("loop: want true (refuse), got false")
	}
}

func TestReorder(t *testing.T) {
	siblings := []Node{{ID: "a"}, {ID: "b"}, {ID: "c"}}
	tests := []struct {
		id    PageID
		index int
		want  []PageID
	}{
		{"x", 0, []PageID{"x", "a", "b", "c"}},  // пришла из другого родителя
		{"x", 3, []PageID{"a", "b", "c", "x"}},  // в конец
		{"x", 99, []PageID{"a", "b", "c", "x"}}, // за краем — прижимается
		{"c", 0, []PageID{"c", "a", "b"}},       // перестановка внутри
		{"a", 2, []PageID{"b", "c", "a"}},       // индекс — среди остальных
		{"b", 1, []PageID{"a", "b", "c"}},       // на свое же место
	}
	for _, tt := range tests {
		if got := Reorder(siblings, tt.id, tt.index); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("Reorder(%s, %d) = %v, want %v", tt.id, tt.index, got, tt.want)
		}
	}
}

func TestVaultPaths(t *testing.T) {
	nodes := []Node{
		{ID: "p", Title: "Проекты"},
		{ID: "n", ParentID: id("p"), Title: "Nexus"},
		{ID: "api", ParentID: id("n"), Title: "API"},
		{ID: "lost", ParentID: id("нет-такой"), Title: "Сирота"},
	}
	got := VaultPaths(nodes)
	want := map[PageID]string{
		"p":   "Проекты",
		"n":   "Проекты/Nexus",
		"api": "Проекты/Nexus/API",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("VaultPaths = %v, want %v", got, want)
	}
}

// pagesDump — дерево плана строкой: «A[текст]{B[]{}}».
func pagesDump(pages []*ImportPage) string {
	var parts []string
	for _, p := range pages {
		parts = append(parts, p.Title+"["+p.Content+"]{"+pagesDump(p.Children)+"}")
	}
	return strings.Join(parts, ",")
}

func files(m map[string]string) []VaultFile {
	var out []VaultFile
	for path, content := range m {
		out = append(out, VaultFile{Path: path, Content: []byte(content)})
	}
	return out
}

func TestPlanImportObsidianVault(t *testing.T) {
	plan := PlanImport(files(map[string]string{
		"Мои заметки/.obsidian/app.json":     "{}",
		"Мои заметки/Проекты.md":             "о проектах",
		"Мои заметки/Проекты/Nexus.md":       "nexus",
		"Мои заметки/Архив/Старое.md":        "старое", // папка без своего .md
		"Мои заметки/картинка.png":           "png",
		"Мои заметки/.trash/удалённое.md":    "x",
		"__MACOSX/Мои заметки/._Проекты.md":  "x",
		"Мои заметки/Вопрос? и #тег.md":      "q",
		"Мои заметки/a.md":                   "1",
		"Мои заметки/A.md":                   "2",
		"Мои заметки/Проекты/Без расширения": "x",
	}), "запасное")

	if len(plan.Wikis) != 1 || plan.Wikis[0].Name != "Мои заметки" {
		t.Fatalf("wikis = %+v", plan.Wikis)
	}
	got := pagesDump(plan.Wikis[0].Pages)
	// a и A разведены, запрещенные символы заменены дефисом, папка без
	// своего .md стала пустой страницей, Проекты.md склеен с папкой
	want := "A[2]{},a (2)[1]{},Архив[]{Старое[старое]{}},Вопрос- и -тег[q]{},Проекты[о проектах]{Nexus[nexus]{}}"
	if got != want {
		t.Errorf("pages:\n got %s\nwant %s", got, want)
	}
	if plan.Renamed != 1 {
		t.Errorf("renamed = %d, want 1 (only «Вопрос?…»)", plan.Renamed)
	}
	var skipped []string
	for _, sk := range plan.Skipped {
		skipped = append(skipped, sk.Path)
	}
	wantSkipped := "Мои заметки/Проекты/Без расширения,Мои заметки/картинка.png"
	if strings.Join(skipped, ",") != wantSkipped {
		t.Errorf("skipped = %v, want %s", skipped, wantSkipped)
	}
}

func TestPlanImportShapes(t *testing.T) {
	// файлы в корне без .obsidian — одна вики с запасным названием
	plan := PlanImport(files(map[string]string{"a.md": "", "b/c.md": ""}), "Архив")
	if len(plan.Wikis) != 1 || plan.Wikis[0].Name != "Архив" {
		t.Errorf("loose files: %+v", plan.Wikis)
	}
	// .obsidian в корне — одна вики, даже если в корне одни папки
	plan = PlanImport(files(map[string]string{".obsidian/app.json": "", "x/a.md": ""}), "Архив")
	if len(plan.Wikis) != 1 || pagesDump(plan.Wikis[0].Pages) != "x[]{a[]{}}" {
		t.Errorf("root vault: %s", pagesDump(plan.Wikis[0].Pages))
	}
	// несколько папок со своим .obsidian — по вики на папку
	plan = PlanImport(files(map[string]string{
		"Дом/.obsidian/app.json": "", "Дом/a.md": "",
		"Работа/.obsidian/app.json": "", "Работа/b.md": "",
	}), "Архив")
	if len(plan.Wikis) != 2 || plan.Wikis[0].Name != "Дом" || plan.Wikis[1].Name != "Работа" {
		t.Errorf("all-wikis archive: %+v", plan.Wikis)
	}
	// выход наверх и битый UTF-8 в вики не попадают
	plan = PlanImport([]VaultFile{
		{Path: "../evil.md", Content: []byte("x")},
		{Path: "bad.md", Content: []byte{0xff, 0xfe}},
		{Path: "ok.md", Content: []byte("ok")},
	}, "Архив")
	if got := pagesDump(plan.Wikis[0].Pages); got != "ok[ok]{}" {
		t.Errorf("unsafe paths: %s", got)
	}
}

func TestArchiveName(t *testing.T) {
	tests := map[string]string{
		"Работа-2026-10-17.zip": "Работа",
		"wiki-2026-10-17.zip":   "wiki",
		"Мои заметки.zip":       "Мои заметки",
		"C:\\vaults\\Дом.zip":   "Дом",
		"a#b.zip":               "a-b",
	}
	for in, want := range tests {
		if got := ArchiveName(in); got != want {
			t.Errorf("ArchiveName(%q) = %q, want %q", in, got, want)
		}
	}
	taken := map[string]bool{"дом": true, "дом (2)": true}
	if got := FreeWikiName("Дом", taken); got != "Дом (3)" {
		t.Errorf("FreeWikiName = %q", got)
	}
}
