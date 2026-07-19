package service

import (
	"context"

	"nexus/internal/domain/fileshare"
	"nexus/pkg/pagination"
)

type FileShareService struct {
	repo    fileshare.Repository
	storage fileshare.Storage
}

func NewFileShareService(repo fileshare.Repository, storage fileshare.Storage) *FileShareService {
	return &FileShareService{repo: repo, storage: storage}
}

func (s *FileShareService) Upload(ctx context.Context, dto *fileshare.UploadDTO) (*fileshare.FileShare, error) {
	if err := dto.Validate(); err != nil {
		return nil, err
	}

	f := fileshare.NewFileShare(dto.FileName, dto.ContentType, dto.Size, "", dto.CatalogID, dto.ExpiresAt, dto.MaxDownloads)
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

func (s *FileShareService) GetByID(ctx context.Context, id fileshare.FileShareID) (*fileshare.FileShare, error) {
	return s.repo.GetByID(ctx, id)
}

func (s *FileShareService) List(ctx context.Context, filter fileshare.Filter, p pagination.Params) (*pagination.Result[*fileshare.FileShare], error) {
	return s.repo.List(ctx, filter, p)
}

func (s *FileShareService) Delete(ctx context.Context, id fileshare.FileShareID) error {
	f, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return err
	}
	if err := s.storage.Delete(ctx, f.StoragePath); err != nil {
		return err
	}
	return s.repo.Delete(ctx, id)
}
