// Package vcard — чтение и запись vCard (RFC 6350).
//
// Пакет знает только формат: строки, их перенос, экранирование и
// параметры. Что означают свойства — решает тот, кто читает карточку.
//
// Пишется vCard 4.0. Читаются и файлы постарше, какими их отдают телефоны:
// 3.0 и 2.1 с параметрами без имени (`TEL;CELL:`) и значениями в
// quoted-printable — так старые Android выгружают кириллицу.
package vcard

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"mime/quotedprintable"
	"sort"
	"strings"
	"unicode/utf8"
)

// ErrMalformed — файл не разбирается как vCard.
var ErrMalformed = errors.New("vcard: malformed")

// Property — одна строка карточки: `группа.ИМЯ;ПАРАМЕТР=значение:значение`.
type Property struct {
	// Group связывает свойства одной записи: `item1.TEL` и `item1.X-ABLabel`.
	Group string
	// Name — в верхнем регистре: имена свойств к регистру не чувствительны.
	Name string
	// Params — имена в верхнем регистре, значения как в файле.
	Params map[string][]string
	// Value — значение как в файле, с экранированием: разбирать его на
	// части и снимать экранирование умеют Text и Components. Quoted-printable
	// уже снят.
	Value string
}

// Param — первое значение параметра или "".
func (p Property) Param(name string) string {
	if v := p.Params[strings.ToUpper(name)]; len(v) > 0 {
		return v[0]
	}
	return ""
}

// HasType — есть ли среди TYPE значение t (без учета регистра).
func (p Property) HasType(t string) bool {
	for _, v := range p.Params["TYPE"] {
		if strings.EqualFold(v, t) {
			return true
		}
	}
	return false
}

// Card — карточка: свойства в порядке файла.
type Card struct {
	Props []Property
}

// All — все свойства с этим именем.
func (c *Card) All(name string) []Property {
	name = strings.ToUpper(name)
	var out []Property
	for _, p := range c.Props {
		if p.Name == name {
			out = append(out, p)
		}
	}
	return out
}

// First — первое свойство с этим именем.
func (c *Card) First(name string) (Property, bool) {
	name = strings.ToUpper(name)
	for _, p := range c.Props {
		if p.Name == name {
			return p, true
		}
	}
	return Property{}, false
}

// InGroup — свойство name из той же группы, что и p: у Apple и Google так
// к телефону приписана его метка.
func (c *Card) InGroup(p Property, name string) (Property, bool) {
	if p.Group == "" {
		return Property{}, false
	}
	name = strings.ToUpper(name)
	for _, q := range c.Props {
		if q.Name == name && strings.EqualFold(q.Group, p.Group) {
			return q, true
		}
	}
	return Property{}, false
}

// Add дописывает свойство.
func (c *Card) Add(p Property) {
	c.Props = append(c.Props, p)
}

/* ------------------------------------------------------------------ */
/* Значения                                                            */
/* ------------------------------------------------------------------ */

// Escape экранирует текст для значения: `\`, `,`, `;` и перевод строки.
func Escape(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch r {
		case '\\':
			b.WriteString(`\\`)
		case ',':
			b.WriteString(`\,`)
		case ';':
			b.WriteString(`\;`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// Text снимает экранирование с текстового значения.
func Text(value string) string {
	if !strings.Contains(value, `\`) {
		return value
	}
	var b strings.Builder
	for i := 0; i < len(value); i++ {
		c := value[i]
		if c != '\\' || i+1 == len(value) {
			b.WriteByte(c)
			continue
		}
		i++
		switch value[i] {
		case 'n', 'N':
			b.WriteByte('\n')
		default:
			b.WriteByte(value[i])
		}
	}
	return b.String()
}

// Components делит значение по неэкранированному sep (`;` у N и ADR, `,` у
// CATEGORIES) и снимает экранирование с каждой части.
func Components(value string, sep byte) []string {
	var out []string
	start := 0
	for i := 0; i < len(value); i++ {
		switch value[i] {
		case '\\':
			i++
		case sep:
			out = append(out, Text(value[start:i]))
			start = i + 1
		}
	}
	return append(out, Text(value[start:]))
}

// Join собирает значение из частей, экранируя каждую.
func Join(parts []string, sep byte) string {
	escaped := make([]string, len(parts))
	for i, p := range parts {
		escaped[i] = Escape(p)
	}
	return strings.Join(escaped, string(sep))
}

/* ------------------------------------------------------------------ */
/* Чтение                                                              */
/* ------------------------------------------------------------------ */

// Parse читает все карточки файла. Строки вне BEGIN/END пропускаются;
// карточка без END — ошибка: файл обрезан, и последний контакт потерялся бы
// молча.
func Parse(r io.Reader) ([]Card, error) {
	lines, err := logicalLines(r)
	if err != nil {
		return nil, err
	}

	var cards []Card
	var current *Card
	depth := 0
	for n, line := range lines {
		if strings.TrimSpace(line) == "" {
			continue
		}
		// между карточками разбирать нечего: там бывает что угодно, вплоть
		// до приписки почтовой программы
		if depth == 0 && !strings.HasPrefix(strings.ToUpper(line), "BEGIN:") &&
			!strings.HasPrefix(strings.ToUpper(line), "END:") {
			continue
		}
		p, err := parseLine(line)
		if err != nil {
			return nil, fmt.Errorf("%w: строка %d: %v", ErrMalformed, n+1, err)
		}

		switch {
		case p.Name == "BEGIN" && strings.EqualFold(p.Value, "VCARD"):
			// вложенная карточка (AGENT в 2.1) — часть внешней, не своя
			depth++
			if depth == 1 {
				current = &Card{}
			}
		case p.Name == "END" && strings.EqualFold(p.Value, "VCARD"):
			if depth == 0 {
				return nil, fmt.Errorf("%w: END:VCARD без BEGIN", ErrMalformed)
			}
			depth--
			if depth == 0 {
				cards = append(cards, *current)
				current = nil
			}
		case depth == 1:
			current.Add(p)
		}
	}
	if depth != 0 {
		return nil, fmt.Errorf("%w: последняя карточка не закрыта END:VCARD", ErrMalformed)
	}
	return cards, nil
}

// logicalLines склеивает перенесенные строки: продолжение начинается с
// пробела или табуляции (RFC 6350, 3.2), а у quoted-printable — строка
// кончается на `=` (мягкий перенос 2.1).
func logicalLines(r io.Reader) ([]string, error) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64<<10), 64<<20)

	var lines []string
	softBreak := false
	for sc.Scan() {
		line := strings.TrimSuffix(sc.Text(), "\r")
		if len(lines) == 0 {
			line = strings.TrimPrefix(line, "\uFEFF")
		}
		switch {
		case softBreak:
			lines[len(lines)-1] = strings.TrimSuffix(lines[len(lines)-1], "=") + line
		case len(lines) > 0 && (strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t")):
			lines[len(lines)-1] += line[1:]
		default:
			lines = append(lines, line)
		}
		last := lines[len(lines)-1]
		softBreak = strings.HasSuffix(last, "=") && isQuotedPrintable(last)
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return lines, nil
}

func isQuotedPrintable(line string) bool {
	head, _, ok := strings.Cut(line, ":")
	return ok && strings.Contains(strings.ToUpper(head), "QUOTED-PRINTABLE")
}

func parseLine(line string) (Property, error) {
	colon := nameEnd(line)
	if colon < 0 {
		return Property{}, errors.New("нет двоеточия")
	}
	head, value := line[:colon], line[colon+1:]

	parts := splitParams(head)
	p := Property{Params: map[string][]string{}, Value: value}
	name := parts[0]
	if dot := strings.LastIndexByte(name, '.'); dot >= 0 {
		p.Group, name = name[:dot], name[dot+1:]
	}
	p.Name = strings.ToUpper(strings.TrimSpace(name))
	if p.Name == "" {
		return Property{}, errors.New("пустое имя свойства")
	}

	for _, param := range parts[1:] {
		key, val, ok := strings.Cut(param, "=")
		if !ok {
			// 2.1: `TEL;CELL;HOME:` — значения TYPE без имени
			key, val = "TYPE", param
		}
		key = strings.ToUpper(strings.TrimSpace(key))
		for _, v := range splitValues(val) {
			p.Params[key] = append(p.Params[key], v)
		}
	}

	if strings.EqualFold(p.Param("ENCODING"), "QUOTED-PRINTABLE") {
		decoded, err := io.ReadAll(quotedprintable.NewReader(strings.NewReader(p.Value)))
		if err != nil {
			return Property{}, fmt.Errorf("quoted-printable: %v", err)
		}
		// в 2.1 значения текстовые, но экранирование у них то же
		p.Value = string(decoded)
		delete(p.Params, "ENCODING")
	}
	return p, nil
}

// nameEnd — первое двоеточие вне кавычек: в значениях параметров оно
// встречается (`LABEL="ул. Ленина: д. 1"`).
func nameEnd(line string) int {
	quoted := false
	for i := 0; i < len(line); i++ {
		switch line[i] {
		case '"':
			quoted = !quoted
		case ':':
			if !quoted {
				return i
			}
		}
	}
	return -1
}

func splitParams(head string) []string {
	var out []string
	quoted := false
	start := 0
	for i := 0; i < len(head); i++ {
		switch head[i] {
		case '"':
			quoted = !quoted
		case ';':
			if !quoted {
				out = append(out, head[start:i])
				start = i + 1
			}
		}
	}
	return append(out, head[start:])
}

// splitValues делит значение параметра по запятым вне кавычек и снимает
// кавычки: `TYPE=work,voice`, `LABEL="а, б"`.
func splitValues(val string) []string {
	var out []string
	quoted := false
	start := 0
	for i := 0; i < len(val); i++ {
		switch val[i] {
		case '"':
			quoted = !quoted
		case ',':
			if !quoted {
				out = append(out, unquote(val[start:i]))
				start = i + 1
			}
		}
	}
	return append(out, unquote(val[start:]))
}

func unquote(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		return s[1 : len(s)-1]
	}
	return s
}

/* ------------------------------------------------------------------ */
/* Запись                                                              */
/* ------------------------------------------------------------------ */

// lineLimit — строка не длиннее 75 октетов без перевода строки (RFC 6350, 3.2).
const lineLimit = 75

// Write пишет карточки vCard 4.0. BEGIN, VERSION и END дописываются сами —
// в карточке их быть не должно.
func Write(w io.Writer, cards []Card) error {
	bw := bufio.NewWriter(w)
	for _, card := range cards {
		writeLine(bw, Property{Name: "BEGIN", Value: "VCARD"})
		writeLine(bw, Property{Name: "VERSION", Value: "4.0"})
		for _, p := range card.Props {
			writeLine(bw, p)
		}
		writeLine(bw, Property{Name: "END", Value: "VCARD"})
	}
	return bw.Flush()
}

func writeLine(w *bufio.Writer, p Property) {
	var b bytes.Buffer
	if p.Group != "" {
		b.WriteString(p.Group)
		b.WriteByte('.')
	}
	b.WriteString(p.Name)

	// параметры по имени: файл выходит одинаковым при одинаковых данных
	keys := make([]string, 0, len(p.Params))
	for k := range p.Params {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		b.WriteByte(';')
		b.WriteString(k)
		b.WriteByte('=')
		for i, v := range p.Params[k] {
			if i > 0 {
				b.WriteByte(',')
			}
			b.WriteString(quoteParam(v))
		}
	}
	b.WriteByte(':')
	b.WriteString(p.Value)

	fold(w, b.String())
}

func quoteParam(v string) string {
	if strings.ContainsAny(v, ":;,\"") || strings.TrimSpace(v) != v {
		// кавычки внутри значения параметра в vCard не экранируются вовсе
		return `"` + strings.ReplaceAll(v, `"`, "'") + `"`
	}
	return v
}

// fold режет строку по 75 октетов, не разрывая символ UTF-8 посередине:
// иначе кириллица на стыке превратилась бы в мусор у строгих читателей.
func fold(w *bufio.Writer, line string) {
	limit := lineLimit
	for len(line) > limit {
		cut := limit
		for cut > 0 && !utf8.RuneStart(line[cut]) {
			cut--
		}
		w.WriteString(line[:cut])
		w.WriteString("\r\n ")
		line = line[cut:]
		// продолжение начинается с пробела — он тоже занимает октет
		limit = lineLimit - 1
	}
	w.WriteString(line)
	w.WriteString("\r\n")
}
