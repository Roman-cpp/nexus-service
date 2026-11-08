package wiki

import (
	"net/url"
	"path"
	"strings"
)

// Link — ссылка в тексте страницы: [[цель#заголовок|подпись]], встраивание
// ![[…]] или обычная ссылка Markdown [текст](адрес) / ![](адрес).
//
// Разбор [[…]] повторяет ui-kit (packages/ui-kit/src/obsidian/wikiLink.ts) и
// проверяется теми же общими примерами (testdata/wiki-links.json — копия
// fixtures/wiki-links.json оттуда): разойдись разбор клиента и сервера,
// сервер считал бы картинку неиспользуемой, а страница ее показывала бы.
type Link struct {
	Embed   bool
	Target  string
	Heading string
	Alias   string
	// Markdown — ссылка вида [текст](адрес): Target — адрес как есть.
	Markdown bool
}

// ParseLinks находит ссылки в тексте страницы. Блоки и строки кода
// пропускаются: `[[Обзор]]` в коде — пример синтаксиса, а не ссылка.
func ParseLinks(text string) []Link {
	var links []Link
	var fence string // открывающая ограда блока кода, пока он открыт
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSuffix(line, "\r")
		if marker := fenceMarker(line); marker != "" {
			switch {
			case fence == "":
				fence = marker
				continue
			case marker[0] == fence[0] && len(marker) >= len(fence) && strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(line), marker[:1])) == "":
				fence = ""
				continue
			}
		}
		if fence != "" {
			continue
		}
		links = append(links, lineLinks(line)...)
	}
	return links
}

// fenceMarker — «```» или «~~~» (и длиннее) в начале строки с отступом не
// больше трех пробелов; пусто — строка не ограда.
func fenceMarker(line string) string {
	trimmed := strings.TrimLeft(line, " ")
	if len(line)-len(trimmed) > 3 || len(trimmed) < 3 {
		return ""
	}
	c := trimmed[0]
	if c != '`' && c != '~' {
		return ""
	}
	n := 0
	for n < len(trimmed) && trimmed[n] == c {
		n++
	}
	if n < 3 {
		return ""
	}
	// у ``` в строке информации не может быть обратной кавычки
	if c == '`' && strings.ContainsRune(trimmed[n:], '`') {
		return ""
	}
	return trimmed[:n]
}

func lineLinks(line string) []Link {
	var links []Link
	for i := 0; i < len(line); i++ {
		switch line[i] {
		case '\\':
			i++ // экранированный символ — текст
		case '`':
			n := runLength(line, i, '`')
			if end := closingRun(line, i+n, n); end >= 0 {
				i = end + n - 1
			} else {
				i += n - 1
			}
		case '!', '[':
			if end := scanWikiLink(line, i); end >= 0 {
				if link, ok := parseWikiLink(line[i:end]); ok {
					links = append(links, link)
				}
				i = end - 1
				continue
			}
			if link, end, ok := markdownLink(line, i); ok {
				links = append(links, link)
				i = end - 1
			}
		}
	}
	return links
}

func runLength(s string, from int, c byte) int {
	n := 0
	for from+n < len(s) && s[from+n] == c {
		n++
	}
	return n
}

// closingRun — начало закрывающей строку кода серии из ровно n обратных
// кавычек; -1, если ее нет.
func closingRun(s string, from, n int) int {
	for i := from; i < len(s); {
		if s[i] != '`' {
			i++
			continue
		}
		m := runLength(s, i, '`')
		if m == n {
			return i
		}
		i += m
	}
	return -1
}

// scanWikiLink — позиция сразу за «]]» ссылки, начинающейся в start (на «[»
// или «!»); -1 — ссылки здесь нет. Правила — как у scanWikiLink в ui-kit:
// ссылка в одну строку, без «[» внутри, закрывается первой парой «]]», и
// до первой «|» должно быть что-то кроме пробелов.
func scanWikiLink(s string, start int) int {
	pos := start
	if pos < len(s) && s[pos] == '!' {
		pos++
	}
	if pos+1 >= len(s) || s[pos] != '[' || s[pos+1] != '[' {
		return -1
	}
	pos += 2

	inTarget, hasTarget := true, false
	for ; pos < len(s); pos++ {
		c := s[pos]
		switch {
		case c == '\n' || c == '\r' || c == '[':
			return -1
		case c == ']':
			if pos+1 >= len(s) || s[pos+1] != ']' {
				continue
			}
			if hasTarget {
				return pos + 2
			}
			return -1
		// «\|» — та же черта, только экранированная для таблицы
		case c == '\\' && pos+1 < len(s) && s[pos+1] == '|':
			inTarget = false
			pos++
		case c == '|':
			inTarget = false
		case inTarget && c != ' ' && c != '\t':
			hasTarget = true
		}
	}
	return -1
}

// parseWikiLink разбирает ссылку целиком — с «[[»/«![[» и «]]».
func parseWikiLink(raw string) (Link, bool) {
	if scanWikiLink(raw, 0) != len(raw) {
		return Link{}, false
	}
	embed := strings.HasPrefix(raw, "!")
	inner := raw[2 : len(raw)-2]
	if embed {
		inner = raw[3 : len(raw)-2]
	}
	inner = strings.ReplaceAll(inner, `\|`, "|")

	target, alias, _ := strings.Cut(inner, "|")
	target, heading, _ := strings.Cut(target, "#")
	return Link{
		Embed:   embed,
		Target:  strings.TrimSpace(target),
		Heading: strings.TrimSpace(heading),
		Alias:   strings.TrimSpace(alias),
	}, true
}

// markdownLink — [текст](адрес) или ![подпись](адрес), начиная со start.
// Разбор упрощенный: без вложенных скобок в тексте и без заголовка в
// кавычках после адреса — для поиска ссылок на картинки этого хватает.
func markdownLink(s string, start int) (Link, int, bool) {
	pos := start
	embed := s[pos] == '!'
	if embed {
		pos++
	}
	if pos >= len(s) || s[pos] != '[' {
		return Link{}, 0, false
	}
	closeText := strings.IndexByte(s[pos+1:], ']')
	if closeText < 0 {
		return Link{}, 0, false
	}
	pos += 1 + closeText + 1
	if pos >= len(s) || s[pos] != '(' {
		return Link{}, 0, false
	}
	rest := s[pos+1:]
	var dest string
	var end int
	if strings.HasPrefix(rest, "<") {
		closeDest := strings.IndexByte(rest, '>')
		if closeDest < 0 {
			return Link{}, 0, false
		}
		dest = rest[1:closeDest]
		closeParen := strings.IndexByte(rest[closeDest:], ')')
		if closeParen < 0 {
			return Link{}, 0, false
		}
		end = pos + 1 + closeDest + closeParen + 1
	} else {
		closeParen := strings.IndexByte(rest, ')')
		if closeParen < 0 {
			return Link{}, 0, false
		}
		dest, _, _ = strings.Cut(strings.TrimSpace(rest[:closeParen]), " ")
		end = pos + 1 + closeParen + 1
	}
	if dest == "" {
		return Link{}, 0, false
	}
	return Link{Embed: embed, Target: dest, Markdown: true}, end, true
}

// ReferencesFile — ссылается ли текст на файл с именем name: ![[схема.png]],
// [[схема.png]], ![[_attachments/схема.png|300]], ![](_attachments/схема.png)
// или ![](схема%20v2.png). Сравнение — по последнему сегменту пути и без
// учета регистра: Obsidian со «кратчайшими» ссылками находит файл по имени,
// где бы он ни лежал.
func ReferencesFile(text, name string) bool {
	for _, link := range ParseLinks(text) {
		if strings.EqualFold(linkFileName(link), name) {
			return true
		}
	}
	return false
}

// linkFileName — имя файла, на который ведет ссылка; пусто — ни на какой
// (ссылка на сайт, якорь на своей странице).
func linkFileName(link Link) string {
	target := link.Target
	if link.Markdown {
		if strings.Contains(target, "://") || strings.HasPrefix(target, "mailto:") {
			return ""
		}
		target, _, _ = strings.Cut(target, "#")
		target, _, _ = strings.Cut(target, "?")
		if unescaped, err := url.PathUnescape(target); err == nil {
			target = unescaped
		}
	}
	if target == "" {
		return ""
	}
	return path.Base(strings.ReplaceAll(target, `\`, "/"))
}
