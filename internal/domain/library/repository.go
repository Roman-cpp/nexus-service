package library

import (
	"context"
	"io"
)

// Repository хранилище книг, полок, закладок и сведений о файлах. Везде
// фильтр по владельцу: чужое — «не найдено», а не «запрещено».
type Repository interface {
	List(ctx context.Context, ownerID string, filter ListFilter) ([]*Summary, error)
	Get(ctx context.Context, ownerID string, id BookID) (*Book, error)
	// Create и Update пишут книгу вместе с полками одной транзакцией.
	Create(ctx context.Context, b *Book) error
	// Update с shelves false полки книги не трогает.
	Update(ctx context.Context, b *Book, shelves bool) error
	// SaveProgress пишет только прогресс, статус и дату начала: читалка
	// сохраняет страницу часто, и затирать ей заметку, которую правят в
	// соседней вкладке, нельзя.
	SaveProgress(ctx context.Context, b *Book) error
	// Delete удаляет книгу с полками, закладками и строками файлов и
	// возвращает ключи объектов хранилища, которые теперь можно удалить.
	Delete(ctx context.Context, ownerID string, id BookID) ([]string, error)

	GetFile(ctx context.Context, ownerID string, bookID BookID, kind FileKind) (*File, error)
	// ReplaceFile ставит файл книги вместо прежнего того же вида и
	// возвращает прежний (nil — его не было). Новый PDF сбрасывает текущую
	// страницу и закладки — они относились к другому документу — и пишет
	// число страниц pageCount.
	ReplaceFile(ctx context.Context, f *File, pageCount *int) (*File, error)
	// DeleteFile удаляет строку файла и возвращает ее; ErrFileNotFound —
	// файла нет.
	DeleteFile(ctx context.Context, ownerID string, bookID BookID, kind FileKind) (*File, error)
	// UsedBytes — сколько байт занимают файлы владельца.
	UsedBytes(ctx context.Context, ownerID string) (int64, error)

	ListShelves(ctx context.Context, ownerID string) ([]*Shelf, error)
	GetShelf(ctx context.Context, ownerID string, id ShelfID) (*Shelf, error)
	// CountShelves — сколько из ids — полки владельца.
	CountShelves(ctx context.Context, ownerID string, ids []ShelfID) (int, error)
	// CreateShelf и UpdateShelf — ErrShelfNameTaken, если название занято.
	CreateShelf(ctx context.Context, s *Shelf) error
	UpdateShelf(ctx context.Context, s *Shelf) error
	// DeleteShelf снимает с полки книги, сами книги остаются.
	DeleteShelf(ctx context.Context, ownerID string, id ShelfID) error

	ListMarks(ctx context.Context, ownerID string, bookID BookID) ([]*PageMark, error)
	GetMark(ctx context.Context, ownerID string, bookID BookID, id MarkID) (*PageMark, error)
	CreateMark(ctx context.Context, m *PageMark) error
	UpdateMark(ctx context.Context, m *PageMark) error
	DeleteMark(ctx context.Context, ownerID string, bookID BookID, id MarkID) error
}

// Storage байты PDF и обложек.
type Storage interface {
	Put(ctx context.Context, path string, r io.Reader) error
	Get(ctx context.Context, path string) (io.ReadSeekCloser, error)
	Delete(ctx context.Context, path string) error
}

// Upload загруженный файл: размер известен заранее — multipart уже на диске
// или в памяти, — поэтому квота проверяется до записи в хранилище.
type Upload struct {
	Reader io.Reader
	Size   int64
	// PageCount — число страниц PDF, которое посчитал клиент (pdf.js);
	// сервер PDF не разбирает. nil — не передано.
	PageCount *int
}

// Service бизнес-логика библиотеки. today — день пользователя (YYYY-MM-DD)
// для дат чтения, которые проставляются сами.
type Service interface {
	List(ctx context.Context, ownerID string, filter ListFilter) ([]*Summary, error)
	Get(ctx context.Context, ownerID string, id BookID) (*Book, error)
	Create(ctx context.Context, ownerID string, dto CreateBookDTO, today string) (*Book, error)
	Update(ctx context.Context, ownerID string, id BookID, dto UpdateBookDTO, today string) (*Book, error)
	SaveProgress(ctx context.Context, ownerID string, id BookID, dto ProgressDTO) (*Book, error)
	Delete(ctx context.Context, ownerID string, id BookID) error

	UploadPDF(ctx context.Context, ownerID string, id BookID, up Upload) (*Book, error)
	UploadCover(ctx context.Context, ownerID string, id BookID, r io.Reader) (*Book, error)
	// OpenFile — файл и его байты; закрыть ReadSeekCloser — забота вызывающего.
	OpenFile(ctx context.Context, ownerID string, id BookID, kind FileKind) (*File, *Book, io.ReadSeekCloser, error)
	DeleteFile(ctx context.Context, ownerID string, id BookID, kind FileKind) (*Book, error)
	Usage(ctx context.Context, ownerID string) (*Usage, error)

	ListShelves(ctx context.Context, ownerID string) ([]*Shelf, error)
	CreateShelf(ctx context.Context, ownerID string, dto CreateShelfDTO) (*Shelf, error)
	UpdateShelf(ctx context.Context, ownerID string, id ShelfID, dto UpdateShelfDTO) (*Shelf, error)
	DeleteShelf(ctx context.Context, ownerID string, id ShelfID) error

	ListMarks(ctx context.Context, ownerID string, bookID BookID) ([]*PageMark, error)
	CreateMark(ctx context.Context, ownerID string, bookID BookID, dto CreateMarkDTO) (*PageMark, error)
	UpdateMark(ctx context.Context, ownerID string, bookID BookID, id MarkID, dto UpdateMarkDTO) (*PageMark, error)
	DeleteMark(ctx context.Context, ownerID string, bookID BookID, id MarkID) error
}
