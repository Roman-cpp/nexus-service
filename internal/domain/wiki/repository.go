package wiki

import (
	"context"
	"io"
)

type Repository interface {
	// ListWikis — все вики владельца по названию, со счётчиком страниц.
	ListWikis(ctx context.Context, ownerID string) ([]*Wiki, error)
	GetWiki(ctx context.Context, ownerID string, id WikiID) (*Wiki, error)
	// CreateWiki — ErrWikiNameTaken, если такое название уже есть.
	CreateWiki(ctx context.Context, w *Wiki) error
	// UpdateWiki — ErrWikiNameTaken при переименовании в занятое.
	UpdateWiki(ctx context.Context, w *Wiki) error
	// DeleteWiki удаляет вики со всеми страницами.
	DeleteWiki(ctx context.Context, ownerID string, id WikiID) error
	// ImportWikis создает вики вместе со страницами одной транзакцией: либо
	// импорт целиком, либо ничего. Страницы каждой вики идут родителями
	// вперед. ErrWikiNameTaken — если название успели занять.
	ImportWikis(ctx context.Context, wikis []ImportedWiki) error

	// Tree — все страницы вики без текста.
	Tree(ctx context.Context, ownerID string, wikiID WikiID) ([]Node, error)
	// GetByID ищет страницу у владельца; в какой она вики, сверяет сервис.
	GetByID(ctx context.Context, ownerID string, id PageID) (*Page, error)
	// Create — ErrTitleTaken, если у соседей такое название уже есть.
	Create(ctx context.Context, p *Page) error
	// Update пишет название и текст, только если в базе версия
	// expectedVersion: иначе ErrVersionConflict (или ErrNotFound, если
	// страницы нет). ErrTitleTaken — при переименовании в занятое.
	Update(ctx context.Context, p *Page, expectedVersion int) error
	// Move переносит страницу к parentID и раздает соседям на новом месте
	// позиции по порядку order — одной транзакцией.
	Move(ctx context.Context, ownerID string, id PageID, parentID *PageID, order []PageID) error
	// Delete удаляет страницу вместе с вложенными.
	Delete(ctx context.Context, ownerID string, id PageID) error
	// EachContent отдает тексты всех страниц вики по одной — для архива,
	// без загрузки всей вики в память.
	EachContent(ctx context.Context, ownerID string, wikiID WikiID, fn func(id PageID, content string) error) error

	// ListAttachments — вложения вики по имени.
	ListAttachments(ctx context.Context, ownerID string, wikiID WikiID) ([]*Attachment, error)
	// GetAttachment ищет вложение в этой вики владельца.
	GetAttachment(ctx context.Context, ownerID string, wikiID WikiID, id AttachmentID) (*Attachment, error)
	// CreateAttachment — ErrAttachmentNameTaken, если имя уже занято.
	CreateAttachment(ctx context.Context, a *Attachment) error
	// RenameAttachment пишет имя и updated_at; ErrAttachmentNameTaken — имя
	// занято, ErrAttachmentNotFound — вложения нет.
	RenameAttachment(ctx context.Context, a *Attachment) error
	DeleteAttachment(ctx context.Context, ownerID string, wikiID WikiID, id AttachmentID) error
	// AttachmentsSize — сколько байт занимают вложения владельца во всех вики.
	AttachmentsSize(ctx context.Context, ownerID string) (int64, error)
}

// AttachmentStorage — байты вложений; то же S3, что у «Диска», но в
// «Диске» они не видны и в его место не входят.
type AttachmentStorage interface {
	Put(ctx context.Context, path string, r io.Reader) error
	Get(ctx context.Context, path string) (io.ReadSeekCloser, error)
	Delete(ctx context.Context, path string) error
}

// ImportedWiki — вики, ее страницы и вложения, готовые к записи. Байты
// вложений к этому моменту уже в хранилище.
type ImportedWiki struct {
	Wiki        *Wiki
	Pages       []*Page
	Attachments []*Attachment
}

// ImportResult — что получилось из архива.
type ImportResult struct {
	Wikis []*Wiki `json:"wikis"`
	Pages int     `json:"pages_count"`
	// Skipped — первые MaxSkippedShown пропущенных файлов; всего их —
	// SkippedCount.
	Skipped      []Skipped `json:"skipped"`
	SkippedCount int       `json:"skipped_count"`
	Renamed      int       `json:"renamed_count"`
	Attachments  int       `json:"attachments_count"`
}

// MaxSkippedShown — сколько пропущенных файлов перечислять в ответе: архив
// с тысячей картинок не должен превращаться в ответ на мегабайт.
const MaxSkippedShown = 100

type Service interface {
	ListWikis(ctx context.Context, ownerID string) ([]*Wiki, error)
	GetWiki(ctx context.Context, ownerID string, id WikiID) (*Wiki, error)
	CreateWiki(ctx context.Context, ownerID string, dto WikiDTO) (*Wiki, error)
	UpdateWiki(ctx context.Context, ownerID string, id WikiID, dto WikiUpdateDTO) (*Wiki, error)
	DeleteWiki(ctx context.Context, ownerID string, id WikiID) error

	Tree(ctx context.Context, ownerID string, wikiID WikiID) ([]Node, error)
	GetByID(ctx context.Context, ownerID string, wikiID WikiID, id PageID) (*Page, error)
	Create(ctx context.Context, ownerID string, wikiID WikiID, dto CreateDTO) (*Page, error)
	Update(ctx context.Context, ownerID string, wikiID WikiID, id PageID, dto UpdateDTO) (*Page, error)
	Move(ctx context.Context, ownerID string, wikiID WikiID, id PageID, dto MoveDTO) (*Page, error)
	Delete(ctx context.Context, ownerID string, wikiID WikiID, id PageID, recursive bool) error

	// WriteArchive пишет одну вики ZIP-архивом хранилища Obsidian.
	WriteArchive(ctx context.Context, ownerID string, wikiID WikiID, w io.Writer) error
	// WriteAllArchive пишет все вики владельца: по папке на вики, и каждая
	// папка — отдельное хранилище Obsidian.
	WriteAllArchive(ctx context.Context, ownerID string, w io.Writer) error
	// Import создает вики из ZIP-архива (выгрузки вики или хранилища
	// Obsidian). name — название вики, если в архиве одна; пусто — из имени
	// файла или папки.
	Import(ctx context.Context, ownerID string, archive io.ReaderAt, size int64, fileName, name string) (*ImportResult, error)

	ListAttachments(ctx context.Context, ownerID string, wikiID WikiID) ([]*Attachment, error)
	// UploadAttachment сохраняет картинку. Занятое имя дополняется « (2)»:
	// вставленный из буфера «image.png» не должен ни затирать прежний, ни
	// отказывать.
	UploadAttachment(ctx context.Context, ownerID string, wikiID WikiID, fileName string, r io.Reader) (*Attachment, error)
	// OpenAttachment открывает байты вложения на чтение.
	OpenAttachment(ctx context.Context, ownerID string, wikiID WikiID, id AttachmentID) (*Attachment, io.ReadSeekCloser, error)
	// RenameAttachment меняет имя. Ссылки на старое имя в страницах не
	// переписываются — клиент предупреждает о них заранее (AttachmentUsage).
	RenameAttachment(ctx context.Context, ownerID string, wikiID WikiID, id AttachmentID, name string) (*Attachment, error)
	DeleteAttachment(ctx context.Context, ownerID string, wikiID WikiID, id AttachmentID) error
	// AttachmentUsage — страницы вики, которые ссылаются на вложение.
	AttachmentUsage(ctx context.Context, ownerID string, wikiID WikiID, id AttachmentID) ([]PageRef, error)
	// AttachmentsQuota — занятое вложениями место владельца и его предел.
	AttachmentsQuota(ctx context.Context, ownerID string) (*Quota, error)
}

type WikiDTO struct {
	Name        string
	Description string
}

// WikiUpdateDTO — частичная правка: nil — поле не меняется.
type WikiUpdateDTO struct {
	Name        *string
	Description *string
}

type CreateDTO struct {
	ParentID *PageID
	Title    string
	Content  string
}

// UpdateDTO — частичная правка: nil — поле не меняется.
type UpdateDTO struct {
	Version int
	Title   *string
	Content *string
}

// MoveDTO — новое место страницы: родитель (nil — корень) и номер среди
// его вложенных, с нуля.
type MoveDTO struct {
	ParentID *PageID
	Position int
}
