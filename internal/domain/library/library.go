// Package library — личная библиотека: книги со ссылкой на внешний ресурс
// и/или загруженным PDF, полки, прогресс чтения и закладки страниц.
// Файлы лежат в том же S3, что и «Диск», но в «Диске» не видны и в его
// место не входят — у библиотеки своя квота.
package library

import (
	"crypto/rand"
	"errors"
	"fmt"
	"time"
)

type (
	BookID  string
	ShelfID string
	MarkID  string
	FileID  string
)

// Status что пользователь делает с книгой.
type Status string

const (
	StatusWant    Status = "want"
	StatusReading Status = "reading"
	StatusDone    Status = "done"
	StatusDropped Status = "dropped"
)

// Color метка полки — та же палитра, что у проектов.
type Color string

const DefaultColor Color = "blue"

// FileKind — PDF книги или ее обложка; у книги не больше одного каждого.
type FileKind string

const (
	KindPDF   FileKind = "pdf"
	KindCover FileKind = "cover"
)

// Перечисления для валидатора: те же списки стоят в тегах DTO (dto.go) и в
// CHECK миграции 000010. Новое значение нужно добавить во все три места.
const (
	statusRule = "oneof=want reading done dropped"
	sortRule   = "oneof=updated title last_read added"
)

const (
	// MaxPDFBytes — один PDF. Совпадает с client_max_body_size общей
	// локации nexus на gateway: больше nginx все равно не пропустит.
	MaxPDFBytes = 100 << 20
	// MaxAuthors и MaxAuthorLen — как CHECK-и не выразить для TEXT[],
	// поэтому только здесь.
	MaxAuthors   = 20
	MaxAuthorLen = 200
)

var (
	// ErrNotFound книги нет либо она чужая — снаружи неразличимо (IDOR).
	ErrNotFound      = errors.New("library: book not found")
	ErrShelfNotFound = errors.New("library: shelf not found")
	ErrMarkNotFound  = errors.New("library: page mark not found")
	ErrFileNotFound  = errors.New("library: file not found")
	// ErrShelfNameTaken название полки уже занято у владельца.
	ErrShelfNameTaken = errors.New("library: shelf name taken")
	// ErrQuotaExceeded файлы владельца не помещаются в квоту.
	ErrQuotaExceeded = errors.New("library: quota exceeded")
	// ErrFileTooLarge PDF больше MaxPDFBytes.
	ErrFileTooLarge = errors.New("library: file too large")
)

// FileInfo что клиенту нужно знать о файле: id меняется при каждой замене,
// поэтому годится и как ETag, и как ключ кеша обложки в адресе.
type FileInfo struct {
	ID        FileID    `json:"id"`
	Size      int64     `json:"size"`
	CreatedAt time.Time `json:"created_at"`
}

// Summary книга в списке — без аннотации и заметки: заметка бывает до
// 100 000 символов, а сетке обложек она не нужна.
type Summary struct {
	ID          BookID     `json:"id"`
	OwnerID     string     `json:"-"`
	Title       string     `json:"title"`
	Authors     []string   `json:"authors"`
	Year        *int       `json:"year"`
	URL         string     `json:"url"`
	Status      Status     `json:"status"`
	Rating      *int       `json:"rating"`
	StartedOn   *string    `json:"started_on"`
	FinishedOn  *string    `json:"finished_on"`
	CurrentPage *int       `json:"current_page"`
	PageCount   *int       `json:"page_count"`
	LastReadAt  *time.Time `json:"last_read_at"`
	ShelfIDs    []ShelfID  `json:"shelf_ids"`
	File        *FileInfo  `json:"file"`
	Cover       *FileInfo  `json:"cover"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

// Book книга целиком.
type Book struct {
	Summary
	Description string `json:"description"`
	Note        string `json:"note"`
}

type Shelf struct {
	ID        ShelfID   `json:"id"`
	OwnerID   string    `json:"-"`
	Name      string    `json:"name"`
	Color     Color     `json:"color"`
	Books     int       `json:"books"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// PageMark закладка страницы PDF.
type PageMark struct {
	ID        MarkID    `json:"id"`
	BookID    BookID    `json:"book_id"`
	OwnerID   string    `json:"-"`
	Page      int       `json:"page"`
	Label     string    `json:"label"`
	CreatedAt time.Time `json:"created_at"`
}

// File строка library_files. Байты — в хранилище под StorageKey.
type File struct {
	ID          FileID
	BookID      BookID
	OwnerID     string
	Kind        FileKind
	ContentType string
	Size        int64
	StorageKey  string
	CreatedAt   time.Time
}

// Usage сколько места заняли PDF и обложки владельца.
type Usage struct {
	Used  int64 `json:"used"`
	Limit int64 `json:"limit"`
}

func NewBook(ownerID string, dto CreateBookDTO) *Book {
	now := time.Now().UTC()
	b := &Book{
		Summary: Summary{
			ID:         BookID(newID()),
			OwnerID:    ownerID,
			Title:      dto.Title,
			Authors:    dto.Authors,
			Year:       dto.Year,
			URL:        dto.URL,
			Status:     *dto.Status,
			Rating:     dto.Rating,
			StartedOn:  dto.StartedOn,
			FinishedOn: dto.FinishedOn,
			ShelfIDs:   dto.ShelfIDs,
			CreatedAt:  now,
			UpdatedAt:  now,
		},
		Description: dto.Description,
		Note:        dto.Note,
	}
	return b
}

func NewShelf(ownerID, name string, color Color) *Shelf {
	now := time.Now().UTC()
	return &Shelf{
		ID:        ShelfID(newID()),
		OwnerID:   ownerID,
		Name:      name,
		Color:     color,
		CreatedAt: now,
		UpdatedAt: now,
	}
}

func NewPageMark(ownerID string, bookID BookID, page int, label string) *PageMark {
	return &PageMark{
		ID:        MarkID(newID()),
		BookID:    bookID,
		OwnerID:   ownerID,
		Page:      page,
		Label:     label,
		CreatedAt: time.Now().UTC(),
	}
}

func NewFile(ownerID string, bookID BookID, kind FileKind, contentType string, size int64) *File {
	id := FileID(newID())
	return &File{
		ID:          id,
		BookID:      bookID,
		OwnerID:     ownerID,
		Kind:        kind,
		ContentType: contentType,
		Size:        size,
		// id в ключе: замена файла пишет новый объект, а старый удаляется
		// после коммита — читатель старой версии не получит половину новой
		StorageKey: fmt.Sprintf("library/%s/%s/%s", ownerID, bookID, id),
		CreatedAt:  time.Now().UTC(),
	}
}

// SetStatus меняет статус и проставляет даты чтения, если их еще нет:
// «Читаю» — начало, «Прочитано» — конец. Заданные даты не трогает, а снять
// их может только пользователь.
func (b *Book) SetStatus(status Status, today string) {
	switch {
	case status == StatusReading && b.StartedOn == nil:
		b.StartedOn = &today
	case status == StatusDone && b.FinishedOn == nil:
		b.FinishedOn = &today
	}
	b.Status = status
}

// Info — сведения о файле для карточки книги.
func (f *File) Info() *FileInfo {
	return &FileInfo{ID: f.ID, Size: f.Size, CreatedAt: f.CreatedAt}
}

func newID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}
