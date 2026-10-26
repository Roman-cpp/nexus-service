package wiki

import (
	"bytes"
	"errors"
	"fmt"
	"net/http"
	"path"
	"strings"
	"time"
	"unicode/utf8"

	"nexus/pkg/validation"
)

type AttachmentID string

// Attachment — картинка вики. Страницы ссылаются на нее по имени —
// ![[схема.png]], как в Obsidian, — поэтому имя уникально внутри вики, а не
// внутри страницы: на одну картинку может ссылаться любая страница.
type Attachment struct {
	ID          AttachmentID `json:"id"`
	OwnerID     string       `json:"-"`
	WikiID      WikiID       `json:"wiki_id"`
	Name        string       `json:"name"`
	ContentType string       `json:"content_type"`
	Size        int64        `json:"size"`
	StorageKey  string       `json:"-"`
	CreatedAt   time.Time    `json:"created_at"`
	UpdatedAt   time.Time    `json:"updated_at"`
}

func NewAttachment(ownerID string, wikiID WikiID, name, contentType string, size int64) *Attachment {
	now := time.Now().UTC()
	id := AttachmentID(newID())
	return &Attachment{
		ID:          id,
		OwnerID:     ownerID,
		WikiID:      wikiID,
		Name:        name,
		ContentType: contentType,
		Size:        size,
		// id в ключе, а не имя: переименование не трогает объект в S3
		StorageKey: fmt.Sprintf("wiki/%s/%s/%s", ownerID, wikiID, id),
		CreatedAt:  now,
		UpdatedAt:  now,
	}
}

// MaxAttachmentBytes — одна картинка. Скриншот 4K в PNG — 5–8 МБ, больше в
// вики обычно не кладут.
const MaxAttachmentBytes = 10 << 20

// MaxAttachmentNameLen — в символах, как CHECK в миграции; вместе с
// расширением.
const MaxAttachmentNameLen = 200

// imageExtensions — что показывает и вики, и Obsidian.
var imageExtensions = map[string]bool{
	".png": true, ".jpg": true, ".jpeg": true, ".gif": true, ".webp": true, ".bmp": true, ".svg": true,
}

// rasterTypes — типы по содержимому, которые принимаются; SVG отдельно:
// http.DetectContentType видит в нем просто XML.
var rasterTypes = map[string]bool{
	"image/png": true, "image/jpeg": true, "image/gif": true, "image/webp": true, "image/bmp": true,
}

const svgType = "image/svg+xml"

// IsImageName — имя файла картинки, которую можно сделать вложением.
func IsImageName(name string) bool {
	return imageExtensions[strings.ToLower(path.Ext(name))]
}

// AttachmentName приводит имя загруженного файла к имени вложения: то, что
// запрещено, заменяется дефисом (как названия страниц при импорте), а не
// отвергает файл — «Снимок 12:30.png» с телефона должен загрузиться.
// Расширение сохраняется, даже если имя приходится обрезать.
func AttachmentName(fileName string) string {
	base := path.Base(strings.ReplaceAll(fileName, `\`, "/"))
	ext := path.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	stem = strings.Map(func(r rune) rune {
		if strings.ContainsRune(forbiddenTitleChars, r) {
			return '-'
		}
		return r
	}, stem)
	stem = strings.TrimLeft(NormalizeTitle(stem), ". ")
	if stem == "" {
		stem = "Без названия"
	}
	if limit := MaxAttachmentNameLen - utf8.RuneCountInString(ext); utf8.RuneCountInString(stem) > limit {
		stem = strings.TrimSpace(string([]rune(stem)[:limit]))
	}
	return stem + strings.ToLower(ext)
}

// ValidateAttachmentName проверяет нормализованное имя вложения. Правила
// те же, что у названия страницы, — из имени получается файл в архиве, — и
// вдобавок нужно расширение картинки: по нему Obsidian решает, встроить ли
// ![[…]] как картинку.
func ValidateAttachmentName(name string) error {
	if err := validateFileName("name", name, MaxAttachmentNameLen); err != nil {
		return err
	}
	if !IsImageName(name) {
		return validation.New("name", "Нужно расширение картинки: .png, .jpg, .jpeg, .gif, .webp, .bmp или .svg")
	}
	if strings.TrimSuffix(name, path.Ext(name)) == "" {
		return validation.New("name", "Имя обязательно")
	}
	return nil
}

// SameImageKind — можно ли переименовать from в to, не обманув браузер:
// SVG отдается как SVG, растр — по содержимому, поэтому граница между ними
// проходит по расширению. Между растровыми расширениями — можно: тип ответа
// все равно берется из сохраненного content_type.
func SameImageKind(from, to string) bool {
	return isSVGName(from) == isSVGName(to)
}

func isSVGName(name string) bool {
	return strings.EqualFold(path.Ext(name), ".svg")
}

// SniffImage определяет тип картинки по содержимому, а не по заголовку
// запроса или расширению: в хранилище не должно попасть ничего, кроме
// картинки. name нужно для SVG — по содержимому его не отличить от любого
// XML. Пустая строка — не картинка (или содержимое не совпало с
// расширением .svg).
func SniffImage(name string, head []byte) string {
	if isSVGName(name) {
		if looksLikeSVG(head) {
			return svgType
		}
		return ""
	}
	t := http.DetectContentType(head)
	if rasterTypes[t] {
		return t
	}
	return ""
}

// looksLikeSVG: в начале файла — пролог XML, комментарии или DOCTYPE, а
// затем корневой <svg. Строже не нужно: показывается SVG только через
// <img>, а напрямую отдается с CSP sandbox — скрипт в нем не исполнится.
func looksLikeSVG(head []byte) bool {
	s := string(bytes.TrimPrefix(head, []byte("\xef\xbb\xbf")))
	for {
		s = strings.TrimLeft(s, " \t\r\n")
		switch {
		case strings.HasPrefix(s, "<?"):
			end := strings.Index(s, "?>")
			if end < 0 {
				return false
			}
			s = s[end+2:]
		case strings.HasPrefix(s, "<!--"):
			end := strings.Index(s, "-->")
			if end < 0 {
				return false
			}
			s = s[end+3:]
		case strings.HasPrefix(s, "<!"):
			end := strings.Index(s, ">")
			if end < 0 {
				return false
			}
			s = s[end+1:]
		default:
			return strings.HasPrefix(s, "<svg") && len(s) > 4 && strings.ContainsRune(" \t\r\n>/", rune(s[4]))
		}
	}
}

// UniqueAttachmentName — name, а если оно занято (taken — имена в нижнем
// регистре), то «схема (2).png», «схема (3).png»… Так же поступает
// Obsidian, когда вставляют файл с занятым именем.
func UniqueAttachmentName(name string, taken map[string]bool) string {
	ext := path.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	candidate := name
	for n := 2; taken[strings.ToLower(candidate)]; n++ {
		suffix := fmt.Sprintf(" (%d)", n)
		runes := []rune(stem)
		if limit := MaxAttachmentNameLen - utf8.RuneCountInString(suffix+ext); len(runes) > limit {
			runes = runes[:limit]
		}
		candidate = string(runes) + suffix + ext
	}
	return candidate
}

// Quota — сколько места заняли вложения владельца во всех его вики.
type Quota struct {
	Used  int64 `json:"used"`
	Limit int64 `json:"limit"`
}

// PageRef — страница, на которой встречается вложение.
type PageRef struct {
	ID    PageID `json:"id"`
	Title string `json:"title"`
}

var (
	// ErrAttachmentNotFound — вложения нет либо оно из чужой вики.
	ErrAttachmentNotFound = errors.New("wiki: attachment not found")
	// ErrAttachmentNameTaken — в вики уже есть вложение с таким именем.
	ErrAttachmentNameTaken = errors.New("wiki: attachment name taken")
	// ErrQuotaExceeded — вложения владельца не помещаются в квоту.
	ErrQuotaExceeded = errors.New("wiki: attachments quota exceeded")
	// ErrAttachmentTooLarge — файл больше MaxAttachmentBytes.
	ErrAttachmentTooLarge = errors.New("wiki: attachment too large")
)
