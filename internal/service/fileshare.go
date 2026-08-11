package service

import (
	"context"
	"errors"
	"io"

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
		ModTime:     f.CreatedAt,
		// Содержимое шары неизменяемо: новый файл — новый токен, поэтому
		// токен и есть версия содержимого.
		ETag:    string(f.Token),
		Content: content,
	}, nil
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
