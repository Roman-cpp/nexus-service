package service

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"nexus/internal/domain/catalog"
	"nexus/internal/domain/fileshare"
	"nexus/pkg/pagination"
)

type FileShareService struct {
	repo        fileshare.Repository
	storage     fileshare.Storage
	catalogRepo catalog.Repository
}

func NewFileShareService(repo fileshare.Repository, storage fileshare.Storage, catalogRepo catalog.Repository) *FileShareService {
	return &FileShareService{repo: repo, storage: storage, catalogRepo: catalogRepo}
}

func (s *FileShareService) Upload(ctx context.Context, ownerID string, dto *fileshare.UploadDTO) (*fileshare.FileShare, error) {
	if err := dto.Validate(); err != nil {
		return nil, err
	}

	if dto.CatalogID != nil {
		if _, err := s.catalogRepo.GetByID(ctx, ownerID, *dto.CatalogID); err != nil {
			return nil, err
		}
	}

	f := fileshare.NewFileShare(ownerID, dto.FileName, dto.ContentType, dto.Size, "", dto.CatalogID, dto.ExpiresAt, dto.MaxDownloads)
	f.StoragePath = string(f.ID)

	if err := s.storage.Put(ctx, f.StoragePath, dto.Reader); err != nil {
		return nil, err
	}

	if err := s.repo.Save(ctx, f); err != nil {
		_ = s.storage.Delete(ctx, f.StoragePath)
		return nil, err
	}

	return f, nil
}

func (s *FileShareService) Download(ctx context.Context, token fileshare.Token) (*fileshare.DownloadResult, error) {
	f, err := s.repo.GetByToken(ctx, token)
	if err != nil {
		return nil, err
	}

	if f.IsExpired() {
		return nil, fileshare.ErrExpired
	}
	if !f.IsDownloadable() {
		return nil, fileshare.ErrDownloadLimitReached
	}

	reader, err := s.storage.Get(ctx, f.StoragePath)
	if err != nil {
		return nil, err
	}

	if err := s.repo.IncrementDownloads(ctx, f.ID); err != nil {
		reader.Close()
		return nil, err
	}

	return &fileshare.DownloadResult{
		FileName:    f.FileName,
		ContentType: f.ContentType,
		Size:        f.Size,
		Reader:      reader,
	}, nil
}

// DownloadAll собирает все файлы владельца в ZIP и пишет его прямо в w —
// потоково, файл за файлом, без буферизации архива целиком. Экспирация и
// лимит скачиваний — свойства публичной ссылки на конкретный файл, к
// собственному экспорту владельца отношения не имеют, поэтому здесь не
// проверяются и счётчик скачиваний не растёт.
//
// Каталоги на диске не существуют (см. StoragePath = ID файла), поэтому
// путь внутри архива строится из дерева каталогов в БД, а не из файловой
// системы. Файл, который не удалось прочитать (запись есть, а на диске
// пусто), пропускается — так один битый файл не рушит скачивание всего
// остального; ошибка записи в сам архив (w недоступен) прерывает архивацию.
func (s *FileShareService) DownloadAll(ctx context.Context, ownerID string, w io.Writer) error {
	files, err := s.repo.ListAllByOwner(ctx, ownerID)
	if err != nil {
		return err
	}

	zw := zip.NewWriter(w)

	pathCache := map[catalog.CatalogID]string{}
	usedPaths := map[string]int{}

	for _, f := range files {
		dir, err := s.catalogZipPath(ctx, ownerID, f.CatalogID, pathCache)
		if err != nil {
			continue
		}

		reader, err := s.storage.Get(ctx, f.StoragePath)
		if err != nil {
			continue
		}

		entry, err := zw.CreateHeader(&zip.FileHeader{
			Name:     uniqueZipEntryName(dir, f.FileName, usedPaths),
			Method:   zip.Deflate,
			Modified: f.ContentUpdatedAt,
		})
		if err != nil {
			reader.Close()
			continue
		}

		_, copyErr := io.Copy(entry, reader)
		reader.Close()
		if copyErr != nil {
			zw.Close()
			return copyErr
		}
	}

	return zw.Close()
}

// catalogZipPath строит путь до каталога внутри архива, поднимаясь по
// ParentID до корня, и кеширует результат: файлы одного каталога не должны
// заново вычитывать всю цепочку родителей.
func (s *FileShareService) catalogZipPath(ctx context.Context, ownerID string, catalogID *catalog.CatalogID, cache map[catalog.CatalogID]string) (string, error) {
	if catalogID == nil {
		return "", nil
	}
	if p, ok := cache[*catalogID]; ok {
		return p, nil
	}

	c, err := s.catalogRepo.GetByID(ctx, ownerID, *catalogID)
	if err != nil {
		return "", err
	}

	parentPath, err := s.catalogZipPath(ctx, ownerID, c.ParentID, cache)
	if err != nil {
		return "", err
	}

	full := sanitizeZipSegment(c.Name)
	if parentPath != "" {
		full = parentPath + "/" + full
	}
	cache[*catalogID] = full
	return full, nil
}

// sanitizeZipSegment защищает архив от каталога с «опасным» именем: имя
// файла (в отличие от имени каталога) уже проверено validate:"filename" и
// не содержит разделителей пути, а вот имя каталога — нет.
func sanitizeZipSegment(name string) string {
	name = strings.NewReplacer("/", "_", "\\", "_").Replace(name)
	name = strings.Trim(name, ". ")
	if name == "" {
		return "_"
	}
	return name
}

// uniqueZipEntryName добавляет « (2)», « (3)» и т.д., если в одном каталоге
// уже встречалось это имя файла: в отличие от файловой системы, БД не
// запрещает тёзок в одной папке, а совпадение путей внутри ZIP при
// распаковке тихо стёрло бы один из файлов.
func uniqueZipEntryName(dir, fileName string, used map[string]int) string {
	key := dir + "/" + fileName
	used[key]++

	name := fileName
	if n := used[key]; n > 1 {
		ext := ""
		base := fileName
		if i := strings.LastIndex(fileName, "."); i > 0 {
			ext = fileName[i:]
			base = fileName[:i]
		}
		name = fmt.Sprintf("%s (%d)%s", base, n, ext)
	}

	if dir == "" {
		return name
	}
	return dir + "/" + name
}

// Preview отличается от Download ровно двумя вещами: не инкрементит счётчик
// скачиваний и отдаёт только типы, безопасные для inline-показа.
func (s *FileShareService) Preview(ctx context.Context, token fileshare.Token) (*fileshare.PreviewResult, error) {
	f, err := s.repo.GetByToken(ctx, token)
	if err != nil {
		return nil, err
	}

	if f.IsExpired() {
		return nil, fileshare.ErrExpired
	}
	// Лимит скачиваний проверяем и здесь: max_downloads ограничивает
	// распространение содержимого, а просмотр — тоже распространение.
	// Сам счётчик при этом не растёт, иначе просмотр сжигал бы квоту.
	if !f.IsDownloadable() {
		return nil, fileshare.ErrDownloadLimitReached
	}

	content, err := s.storage.Get(ctx, f.StoragePath)
	if err != nil {
		return nil, err
	}

	contentType, ok := fileshare.ResolveInlineType(f.FileName, f.ContentType)
	if !ok {
		// Не двоичный формат из белого списка — остаётся шанс, что это
		// текст. Решают сами байты, а не заявленный тип: браузер при
		// загрузке проставляет его как придётся, и почти всё, что можно
		// открыть блокнотом, приезжает как application/octet-stream.
		contentType, err = resolveTextType(content)
		if err != nil {
			content.Close()
			return nil, err
		}
	}

	return &fileshare.PreviewResult{
		FileName:    f.FileName,
		ContentType: contentType,
		ModTime:     f.ContentUpdatedAt,
		// Токен как версия содержимого больше не годится: содержимое можно
		// перезаписать через UpdateContent, а токен при этом сохраняется —
		// в этом весь смысл правки, публичные ссылки не должны ломаться.
		// Поэтому версия — момент последней записи байтов. Токен оставлен в
		// составе, чтобы ETag не совпал у двух разных файлов, обновлённых
		// в одну и ту же наносекунду.
		ETag:    fmt.Sprintf("%s-%d", f.Token, f.ContentUpdatedAt.UnixNano()),
		Content: content,
	}, nil
}

// countingReader считает байты, прошедшие сквозь него. Нужен, потому что
// Storage.Put принимает io.Reader и длину не возвращает, а размер требуется
// записать в БД: из него берётся Content-Length при скачивании.
type countingReader struct {
	r io.Reader
	n int64
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	return n, err
}

// UpdateContent перезаписывает содержимое файла на месте.
//
// Блоб лежит под идентификатором записи (StoragePath = string(ID)), поэтому
// перезапись не создаёт новую запись: id, токен, публичная ссылка, каталог и
// счётчик скачиваний сохраняются. Меняются только размер, тип и версия
// содержимого.
func (s *FileShareService) UpdateContent(ctx context.Context, ownerID string, id fileshare.FileShareID, dto *fileshare.UpdateContentDTO) (*fileshare.FileShare, error) {
	if err := dto.Validate(); err != nil {
		return nil, err
	}

	f, err := s.repo.GetByID(ctx, ownerID, id)
	if err != nil {
		return nil, err
	}

	counting := &countingReader{r: dto.Reader}
	if err := s.storage.Put(ctx, f.StoragePath, counting); err != nil {
		return nil, err
	}

	f.Size = counting.n
	if dto.ContentType != "" {
		f.ContentType = dto.ContentType
	}
	f.ContentUpdatedAt = time.Now()

	// Откатить запись на диске уже нечем — прежние байты перезаписаны, и
	// Storage их не версионирует. Поэтому при отказе БД запись останется со
	// старым размером, а на диске будет новое содержимое: скачивание отдаст
	// неверный Content-Length. Закрыть это окно можно только записью во
	// временный путь с последующей заменой, то есть расширением Storage;
	// пока сознательно живём с ним — запись в локальную SQLite отказывает
	// разве что при заполненном диске.
	if err := s.repo.UpdateContent(ctx, f); err != nil {
		return nil, err
	}

	return f, nil
}

func (s *FileShareService) GetByID(ctx context.Context, ownerID string, id fileshare.FileShareID) (*fileshare.FileShare, error) {
	return s.repo.GetByID(ctx, ownerID, id)
}

func (s *FileShareService) List(ctx context.Context, ownerID string, filter fileshare.Filter, p pagination.Params) (*pagination.Result[*fileshare.FileShare], error) {
	return s.repo.List(ctx, ownerID, filter, p)
}

// Update переименовывает файл и/или переносит его в другой каталог.
// Файл на диске не трогается: он лежит под идентификатором записи, а имя —
// это метаданные, которые уходят клиенту в Content-Disposition.
func (s *FileShareService) Update(ctx context.Context, ownerID string, id fileshare.FileShareID, dto fileshare.UpdateDTO) (*fileshare.FileShare, error) {
	dto.Normalize()
	if err := dto.Validate(); err != nil {
		return nil, err
	}

	f, err := s.repo.GetByID(ctx, ownerID, id)
	if err != nil {
		return nil, err
	}

	if dto.FileName != nil {
		f.FileName = *dto.FileName
	}
	if dto.Move {
		// каталог-получатель обязан существовать и принадлежать тому же
		// пользователю, иначе файл уехал бы в чужую папку
		if dto.CatalogID != nil {
			if _, err := s.catalogRepo.GetByID(ctx, ownerID, *dto.CatalogID); err != nil {
				return nil, err
			}
		}
		f.CatalogID = dto.CatalogID
	}

	if err := s.repo.Update(ctx, f); err != nil {
		return nil, err
	}

	return f, nil
}

// resolveTextType читает начало содержимого и возвращает Content-Type, с
// которым его можно показать текстом, либо ErrPreviewUnsupported.
//
// Тип всегда text/plain, каким бы ни было расширение: вместе с nosniff это
// и есть защита от stored XSS — HTML и SVG браузер покажет исходником.
// Меняется только метка кодировки, чтобы кириллица в cp1251 не превратилась
// в мусор.
//
// После пробы курсор возвращается в начало: тот же поток уходит в
// http.ServeContent, который сам разбирается с Range и длиной.
func resolveTextType(content io.ReadSeeker) (string, error) {
	sample := make([]byte, fileshare.TextSampleSize)
	n, err := io.ReadFull(content, sample)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return "", err
	}

	charset, ok := fileshare.DetectTextCharset(sample[:n])
	if !ok {
		return "", fileshare.ErrPreviewUnsupported
	}

	if _, err := content.Seek(0, io.SeekStart); err != nil {
		return "", err
	}

	return "text/plain; charset=" + charset, nil
}

func (s *FileShareService) Delete(ctx context.Context, ownerID string, id fileshare.FileShareID) error {
	f, err := s.repo.GetByID(ctx, ownerID, id)
	if err != nil {
		return err
	}
	if err := s.storage.Delete(ctx, f.StoragePath); err != nil {
		return err
	}
	return s.repo.Delete(ctx, ownerID, id)
}
