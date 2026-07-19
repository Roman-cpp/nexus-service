package fileshare

import (
	"io"
	"time"

	"nexus/internal/domain/catalog"
)

const MaxFileSize = 100 << 20 // 100 MB

type UploadDTO struct {
	FileName     string
	ContentType  string
	Size         int64
	Reader       io.Reader
	CatalogID    *catalog.CatalogID
	ExpiresAt    *time.Time
	MaxDownloads *int
}

func (d *UploadDTO) Validate() error {
	if d.FileName == "" {
		return ErrInvalidFileName
	}
	if d.Size <= 0 || d.Size > MaxFileSize {
		return ErrFileTooLarge
	}
	return nil
}

type DownloadResult struct {
	FileName    string
	ContentType string
	Size        int64
	Reader      io.ReadCloser
}
