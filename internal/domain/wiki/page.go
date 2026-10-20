// Package wiki — личные вики пользователя: у каждой своё дерево страниц в
// markdown с синтаксисом Obsidian и своя выгрузка хранилищем Obsidian
// (docs/tz-wiki.md в корневом репозитории).
package wiki

import (
	"crypto/rand"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"nexus/pkg/validation"
)

type PageID string

type WikiID string

// Wiki — одна вики пользователя: своё дерево страниц, своё название, свой
// архив. В Obsidian ей соответствует отдельное хранилище.
type Wiki struct {
	ID          WikiID `json:"id"`
	OwnerID     string `json:"-"`
	Name        string `json:"name"`
	Description string `json:"description"`
	// PagesCount считается запросом — для карточки в списке вики.
	PagesCount int       `json:"pages_count"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

func NewWiki(ownerID, name, description string) *Wiki {
	now := time.Now().UTC()
	return &Wiki{
		ID:          WikiID(newID()),
		OwnerID:     ownerID,
		Name:        name,
		Description: description,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
}

// Page — страница вики. Content хранится как есть, в синтаксисе Obsidian:
// рендер — забота клиента, а в архив текст уходит без преобразований.
type Page struct {
	ID       PageID  `json:"id"`
	OwnerID  string  `json:"-"`
	WikiID   WikiID  `json:"wiki_id"`
	ParentID *PageID `json:"parent_id"`
	Title    string  `json:"title"`
	Position int     `json:"position"`
	Content  string  `json:"content"`
	// Version растет при каждой правке названия или текста. PATCH обязан
	// прислать версию, которую правил, — иначе правка с телефона молча
	// затерла бы правку с компьютера.
	Version   int       `json:"version"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Node — страница в дереве: все, кроме текста. Дерево грузится целиком
// для навигации, и тащить в нем тексты всех страниц незачем.
type Node struct {
	ID        PageID    `json:"id"`
	ParentID  *PageID   `json:"parent_id"`
	Title     string    `json:"title"`
	Position  int       `json:"position"`
	UpdatedAt time.Time `json:"updated_at"`
}

func New(ownerID string, wikiID WikiID, parentID *PageID, title, content string, position int) *Page {
	now := time.Now().UTC()
	return &Page{
		ID:        newID(),
		OwnerID:   ownerID,
		WikiID:    wikiID,
		ParentID:  parentID,
		Title:     title,
		Position:  position,
		Content:   content,
		Version:   1,
		CreatedAt: now,
		UpdatedAt: now,
	}
}

// MaxTitleLen — в символах, как CHECK в миграции.
const MaxTitleLen = 200

// MaxContentBytes — 1 МиБ в UTF-8, как CHECK в миграции. В байтах, а не в
// символах: так считает Postgres (octet_length), и так растет архив.
const MaxContentBytes = 1 << 20

// forbiddenTitleChars ломают либо имя файла в архиве (/ \ : * ? " < > |),
// либо синтаксис ссылок Obsidian: # — заголовок, ^ — блок, [ ] — сама
// ссылка, | — подпись.
const forbiddenTitleChars = `/\:*?"<>|#^[]`

// NormalizeTitle приводит название к виду, в котором оно хранится. Переводы
// строк и табуляции StripControl оставляет (они нужны тексту), а в имени
// файла им не место — все пробельное схлопывается в один пробел.
func NormalizeTitle(title string) string {
	return strings.Join(strings.Fields(validation.StripControl(title)), " ")
}

// ValidateTitle проверяет уже нормализованное название страницы.
func ValidateTitle(title string) error {
	return validateFileName("title", title, MaxTitleLen)
}

// MaxWikiNameLen — в символах, как CHECK в миграции.
const MaxWikiNameLen = 100

// MaxDescriptionLen — описание вики, в символах.
const MaxDescriptionLen = 500

// ValidateWikiName проверяет нормализованное название вики. Правила те же,
// что у страницы: в общем архиве из названия получается папка.
func ValidateWikiName(name string) error {
	return validateFileName("name", name, MaxWikiNameLen)
}

func ValidateDescription(description string) error {
	if utf8.RuneCountInString(description) > MaxDescriptionLen {
		return validation.New("description", fmt.Sprintf("Не длиннее %d символов", MaxDescriptionLen))
	}
	return nil
}

// validateFileName — правила для всего, из чего получается имя файла или
// папки в архиве.
func validateFileName(field, value string, maxLen int) error {
	switch {
	case value == "":
		return validation.New(field, "Название обязательно")
	case utf8.RuneCountInString(value) > maxLen:
		return validation.New(field, fmt.Sprintf("Не длиннее %d символов", maxLen))
	case strings.ContainsAny(value, forbiddenTitleChars):
		return validation.New(field, `Нельзя использовать символы / \ : * ? " < > | # ^ [ ]`)
	// файл с точкой в начале Obsidian считает скрытым и не показывает,
	// а «.obsidian» в корне архива — это его настройки
	case strings.HasPrefix(value, "."):
		return validation.New(field, "Название не может начинаться с точки")
	}
	return nil
}

// ValidateContent проверяет размер текста.
func ValidateContent(content string) error {
	if len(content) > MaxContentBytes {
		return validation.New("content", "Страница больше 1 МБ")
	}
	return nil
}

func newID() PageID {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return PageID(fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:]))
}

var (
	// ErrWikiNotFound — вики нет либо она чужая.
	ErrWikiNotFound = errors.New("wiki: wiki not found")
	// ErrWikiNameTaken — у владельца уже есть вики с таким названием.
	ErrWikiNameTaken = errors.New("wiki: wiki name taken")
	// ErrNotFound — страницы нет либо она чужая или из другой вики:
	// снаружи неразличимо.
	ErrNotFound = errors.New("wiki: page not found")
	// ErrTitleTaken — у соседей уже есть страница с таким названием.
	ErrTitleTaken = errors.New("wiki: title taken")
	// ErrVersionConflict — страницу успели изменить после того, как ее
	// открыли на правку.
	ErrVersionConflict = errors.New("wiki: version conflict")
	// ErrCyclicParent — страницу пытаются положить внутрь нее самой.
	ErrCyclicParent = errors.New("wiki: cyclic parent")
	// ErrHasChildren — удаление страницы с вложенными без recursive.
	ErrHasChildren = errors.New("wiki: page has children")
)
