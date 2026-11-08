package service

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"log"
	"time"

	"nexus/internal/domain/library"
	"nexus/pkg/validation"
)

// pdfHeaderWindow — где искать сигнатуру %PDF-: спецификация разрешает
// мусор перед ней в первых 1024 байтах, и читалки его прощают.
const pdfHeaderWindow = 1024

// LibraryService бизнес-логика библиотеки: проверка полок владельца, даты
// чтения, которые ставятся сами, файлы с квотой.
type LibraryService struct {
	repo    library.Repository
	storage library.Storage
	quota   int64
}

func NewLibraryService(repo library.Repository, storage library.Storage, quota int64) *LibraryService {
	return &LibraryService{repo: repo, storage: storage, quota: quota}
}

func (s *LibraryService) List(ctx context.Context, ownerID string, filter library.ListFilter) ([]*library.Summary, error) {
	return s.repo.List(ctx, ownerID, filter)
}

func (s *LibraryService) Get(ctx context.Context, ownerID string, id library.BookID) (*library.Book, error) {
	return s.repo.Get(ctx, ownerID, id)
}

func (s *LibraryService) Create(ctx context.Context, ownerID string, dto library.CreateBookDTO, today string) (*library.Book, error) {
	dto.Normalize()
	if err := dto.Validate(); err != nil {
		return nil, err
	}
	if err := s.requireShelves(ctx, ownerID, dto.ShelfIDs); err != nil {
		return nil, err
	}
	b := library.NewBook(ownerID, dto)
	b.SetStatus(b.Status, today)
	if err := s.repo.Create(ctx, b); err != nil {
		return nil, err
	}
	logLibrary("book created", ownerID, string(b.ID))
	return s.repo.Get(ctx, ownerID, b.ID)
}

// Update частично правит книгу. Смена статуса проставляет даты чтения, если
// их нет и в этом же запросе их не задали явно.
func (s *LibraryService) Update(ctx context.Context, ownerID string, id library.BookID, dto library.UpdateBookDTO, today string) (*library.Book, error) {
	dto.Normalize()
	if err := dto.Validate(); err != nil {
		return nil, err
	}
	b, err := s.repo.Get(ctx, ownerID, id)
	if err != nil {
		return nil, err
	}
	if dto.ShelfIDs != nil {
		if err := s.requireShelves(ctx, ownerID, *dto.ShelfIDs); err != nil {
			return nil, err
		}
		b.ShelfIDs = *dto.ShelfIDs
	}
	if dto.Title != nil {
		b.Title = *dto.Title
	}
	if dto.Authors != nil {
		b.Authors = *dto.Authors
	}
	if dto.Description != nil {
		b.Description = *dto.Description
	}
	if dto.URL != nil {
		b.URL = *dto.URL
	}
	if dto.Note != nil {
		b.Note = *dto.Note
	}
	if dto.Year.Set {
		b.Year = dto.Year.Value
	}
	if dto.Rating.Set {
		b.Rating = dto.Rating.Value
	}
	if dto.StartedOn.Set {
		b.StartedOn = dto.StartedOn.Value
	}
	if dto.FinishedOn.Set {
		b.FinishedOn = dto.FinishedOn.Value
	}
	if dto.Status != nil && *dto.Status != b.Status {
		b.SetStatus(*dto.Status, today)
	}
	b.UpdatedAt = time.Now().UTC()
	if err := s.repo.Update(ctx, b, dto.ShelfIDs != nil); err != nil {
		return nil, err
	}
	logLibrary("book updated", ownerID, string(b.ID))
	return b, nil
}

// SaveProgress — страница из читалки. Первое чтение книги из «Хочу
// прочитать» переводит ее в «Читаю» с сегодняшней датой начала (ТЗ §2.1);
// остальные статусы чтение не меняет: перечитывать прочитанное можно.
func (s *LibraryService) SaveProgress(ctx context.Context, ownerID string, id library.BookID, dto library.ProgressDTO) (*library.Book, error) {
	if err := dto.Validate(); err != nil {
		return nil, err
	}
	b, err := s.repo.Get(ctx, ownerID, id)
	if err != nil {
		return nil, err
	}
	if b.File == nil {
		return nil, library.ErrFileNotFound
	}
	if b.PageCount != nil && dto.Page > *b.PageCount {
		return nil, validation.New("page", "В книге меньше страниц")
	}
	now := time.Now().UTC()
	b.CurrentPage = &dto.Page
	b.LastReadAt = &now
	if b.Status == library.StatusWant {
		b.SetStatus(library.StatusReading, dto.Today)
	}
	if err := s.repo.SaveProgress(ctx, b); err != nil {
		return nil, err
	}
	return b, nil
}

// Delete идемпотентен, как у проектов: фронт удаляет оптимистично.
func (s *LibraryService) Delete(ctx context.Context, ownerID string, id library.BookID) error {
	keys, err := s.repo.Delete(ctx, ownerID, id)
	if errors.Is(err, library.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	s.deleteObjects(ctx, keys...)
	logLibrary("book deleted", ownerID, string(id))
	return nil
}

// ── Файлы ───────────────────────────────────────────────────────────────────

// UploadPDF ставит PDF книги вместо прежнего. Тело не читается в память:
// сигнатура проверяется по первым байтам, остальное потоком уходит в S3.
func (s *LibraryService) UploadPDF(ctx context.Context, ownerID string, id library.BookID, up library.Upload) (*library.Book, error) {
	switch {
	case up.Size > library.MaxPDFBytes:
		return nil, library.ErrFileTooLarge
	case up.Size == 0:
		return nil, validation.New("file", "Файл пустой")
	}
	if up.PageCount != nil && *up.PageCount < 1 {
		return nil, validation.New("page_count", "Ожидается целое число больше нуля")
	}
	if _, err := s.repo.Get(ctx, ownerID, id); err != nil {
		return nil, err
	}

	br := bufio.NewReaderSize(up.Reader, pdfHeaderWindow)
	head, err := br.Peek(pdfHeaderWindow)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, bufio.ErrBufferFull) {
		return nil, err
	}
	if !hasPDFHeader(head) {
		return nil, validation.New("file", "Нужен файл PDF")
	}

	f := library.NewFile(ownerID, id, library.KindPDF, "application/pdf", up.Size)
	if err := s.replaceFile(ctx, f, br, up.PageCount); err != nil {
		return nil, err
	}
	logLibrary("pdf uploaded", ownerID, string(id))
	return s.repo.Get(ctx, ownerID, id)
}

// UploadCover — JPEG или PNG; клиент заранее ужимает обложку, так что
// хватает общих для картинок пределов readImage.
func (s *LibraryService) UploadCover(ctx context.Context, ownerID string, id library.BookID, r io.Reader) (*library.Book, error) {
	if _, err := s.repo.Get(ctx, ownerID, id); err != nil {
		return nil, err
	}
	data, format, problem, err := readImage(r)
	if err != nil {
		return nil, err
	}
	if problem != "" {
		return nil, validation.New("file", "Обложка: "+problem)
	}
	f := library.NewFile(ownerID, id, library.KindCover, "image/"+format, int64(len(data)))
	if err := s.replaceFile(ctx, f, bytes.NewReader(data), nil); err != nil {
		return nil, err
	}
	logLibrary("cover uploaded", ownerID, string(id))
	return s.repo.Get(ctx, ownerID, id)
}

// replaceFile: квота → байты в хранилище → строка в базе → удаление
// прежних байт. Сбой между записью байт и базы оставляет новый объект
// сиротой — его удаляем сразу.
func (s *LibraryService) replaceFile(ctx context.Context, f *library.File, r io.Reader, pageCount *int) error {
	if err := s.checkQuota(ctx, f.OwnerID, f.BookID, f.Kind, f.Size); err != nil {
		return err
	}
	if err := s.storage.Put(ctx, f.StorageKey, r); err != nil {
		return err
	}
	old, err := s.repo.ReplaceFile(ctx, f, pageCount)
	if err != nil {
		s.deleteObjects(ctx, f.StorageKey)
		return err
	}
	if old != nil {
		s.deleteObjects(ctx, old.StorageKey)
	}
	return nil
}

func (s *LibraryService) OpenFile(ctx context.Context, ownerID string, id library.BookID, kind library.FileKind) (*library.File, *library.Book, io.ReadSeekCloser, error) {
	b, err := s.repo.Get(ctx, ownerID, id)
	if err != nil {
		return nil, nil, nil, err
	}
	f, err := s.repo.GetFile(ctx, ownerID, id, kind)
	if err != nil {
		return nil, nil, nil, err
	}
	rc, err := s.storage.Get(ctx, f.StorageKey)
	if err != nil {
		return nil, nil, nil, err
	}
	return f, b, rc, nil
}

// DeleteFile — отсутствующий файл не ошибка, как и удаление книги.
func (s *LibraryService) DeleteFile(ctx context.Context, ownerID string, id library.BookID, kind library.FileKind) (*library.Book, error) {
	f, err := s.repo.DeleteFile(ctx, ownerID, id, kind)
	switch {
	case errors.Is(err, library.ErrFileNotFound):
	case err != nil:
		return nil, err
	default:
		s.deleteObjects(ctx, f.StorageKey)
		logLibrary(string(kind)+" deleted", ownerID, string(id))
	}
	return s.repo.Get(ctx, ownerID, id)
}

func (s *LibraryService) Usage(ctx context.Context, ownerID string) (*library.Usage, error) {
	used, err := s.repo.UsedBytes(ctx, ownerID)
	if err != nil {
		return nil, err
	}
	return &library.Usage{Used: used, Limit: s.quota}, nil
}

// checkQuota — поместится ли файл size вместо прежнего того же вида. Две
// загрузки разом могут вдвоем чуть превысить предел: квота — защита от
// случайного «залить гигабайт», а не учет до байта (как у вики).
func (s *LibraryService) checkQuota(ctx context.Context, ownerID string, bookID library.BookID, kind library.FileKind, size int64) error {
	used, err := s.repo.UsedBytes(ctx, ownerID)
	if err != nil {
		return err
	}
	old, err := s.repo.GetFile(ctx, ownerID, bookID, kind)
	switch {
	case errors.Is(err, library.ErrFileNotFound):
	case err != nil:
		return err
	default:
		used -= old.Size
	}
	if used+size > s.quota {
		return library.ErrQuotaExceeded
	}
	return nil
}

// deleteObjects удаляет байты, на которые база уже не ссылается. Сбой — не
// ошибка запроса: запись удалена, а осиротевший объект виден в логе.
func (s *LibraryService) deleteObjects(ctx context.Context, keys ...string) {
	for _, key := range keys {
		if err := s.storage.Delete(context.WithoutCancel(ctx), key); err != nil {
			log.Printf("library: orphaned storage object: %v", err)
		}
	}
}

// ── Полки ───────────────────────────────────────────────────────────────────

func (s *LibraryService) ListShelves(ctx context.Context, ownerID string) ([]*library.Shelf, error) {
	return s.repo.ListShelves(ctx, ownerID)
}

func (s *LibraryService) CreateShelf(ctx context.Context, ownerID string, dto library.CreateShelfDTO) (*library.Shelf, error) {
	dto.Normalize()
	if err := dto.Validate(); err != nil {
		return nil, err
	}
	sh := library.NewShelf(ownerID, dto.Name, *dto.Color)
	if err := s.repo.CreateShelf(ctx, sh); err != nil {
		return nil, err
	}
	return sh, nil
}

func (s *LibraryService) UpdateShelf(ctx context.Context, ownerID string, id library.ShelfID, dto library.UpdateShelfDTO) (*library.Shelf, error) {
	dto.Normalize()
	if err := dto.Validate(); err != nil {
		return nil, err
	}
	sh, err := s.repo.GetShelf(ctx, ownerID, id)
	if err != nil {
		return nil, err
	}
	if dto.Name != nil {
		sh.Name = *dto.Name
	}
	if dto.Color != nil {
		sh.Color = *dto.Color
	}
	sh.UpdatedAt = time.Now().UTC()
	if err := s.repo.UpdateShelf(ctx, sh); err != nil {
		return nil, err
	}
	return sh, nil
}

func (s *LibraryService) DeleteShelf(ctx context.Context, ownerID string, id library.ShelfID) error {
	if err := s.repo.DeleteShelf(ctx, ownerID, id); err != nil && !errors.Is(err, library.ErrShelfNotFound) {
		return err
	}
	return nil
}

// requireShelves — все ли ids — полки владельца. Чужая или удаленная полка
// — ошибка поля, а не молчаливый пропуск: иначе книга «встала бы на полку»,
// которой у нее потом не окажется.
func (s *LibraryService) requireShelves(ctx context.Context, ownerID string, ids []library.ShelfID) error {
	if len(ids) == 0 {
		return nil
	}
	n, err := s.repo.CountShelves(ctx, ownerID, ids)
	if err != nil {
		return err
	}
	if n != len(ids) {
		return validation.New("shelf_ids", "Полка не найдена — обновите страницу")
	}
	return nil
}

// ── Закладки страниц ────────────────────────────────────────────────────────

func (s *LibraryService) ListMarks(ctx context.Context, ownerID string, bookID library.BookID) ([]*library.PageMark, error) {
	if _, err := s.repo.Get(ctx, ownerID, bookID); err != nil {
		return nil, err
	}
	return s.repo.ListMarks(ctx, ownerID, bookID)
}

func (s *LibraryService) CreateMark(ctx context.Context, ownerID string, bookID library.BookID, dto library.CreateMarkDTO) (*library.PageMark, error) {
	dto.Normalize()
	if err := dto.Validate(); err != nil {
		return nil, err
	}
	b, err := s.repo.Get(ctx, ownerID, bookID)
	if err != nil {
		return nil, err
	}
	if b.File == nil {
		return nil, library.ErrFileNotFound
	}
	if b.PageCount != nil && dto.Page > *b.PageCount {
		return nil, validation.New("page", "В книге меньше страниц")
	}
	m := library.NewPageMark(ownerID, bookID, dto.Page, dto.Label)
	if err := s.repo.CreateMark(ctx, m); err != nil {
		return nil, err
	}
	return m, nil
}

func (s *LibraryService) UpdateMark(ctx context.Context, ownerID string, bookID library.BookID, id library.MarkID, dto library.UpdateMarkDTO) (*library.PageMark, error) {
	dto.Normalize()
	if err := dto.Validate(); err != nil {
		return nil, err
	}
	m, err := s.repo.GetMark(ctx, ownerID, bookID, id)
	if err != nil {
		return nil, err
	}
	m.Label = *dto.Label
	if err := s.repo.UpdateMark(ctx, m); err != nil {
		return nil, err
	}
	return m, nil
}

func (s *LibraryService) DeleteMark(ctx context.Context, ownerID string, bookID library.BookID, id library.MarkID) error {
	if err := s.repo.DeleteMark(ctx, ownerID, bookID, id); err != nil && !errors.Is(err, library.ErrMarkNotFound) {
		return err
	}
	return nil
}

// hasPDFHeader — сигнатура %PDF-1.x или %PDF-2.x в начале строки. Просто
// подстроки мало: ее содержит любой текст о PDF, например скрипт, который
// их генерирует.
func hasPDFHeader(head []byte) bool {
	for i := 0; ; {
		j := bytes.Index(head[i:], []byte("%PDF-"))
		if j < 0 {
			return false
		}
		at := i + j
		atLineStart := at == 0 || head[at-1] == '\n' || head[at-1] == '\r'
		if atLineStart && len(head) >= at+7 && (head[at+5] == '1' || head[at+5] == '2') && head[at+6] == '.' {
			return true
		}
		i = at + 1
	}
}

// logLibrary — модифицирующие операции. Названия книг в лог не идут.
func logLibrary(action, ownerID, bookID string) {
	log.Printf("library %s owner_id=%s book_id=%s", action, ownerID, bookID)
}
