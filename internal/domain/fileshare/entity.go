package fileshare

import (
	"crypto/rand"
	"fmt"
	"time"

	"nexus/internal/domain/catalog"
)

type FileShareID string
type Token string

type FileShare struct {
	ID           FileShareID        `json:"id"`
	OwnerID      string             `json:"owner_id"`
	FileName     string             `json:"file_name"`
	Size         int64              `json:"size"`
	ContentType  string             `json:"content_type"`
	StoragePath  string             `json:"-"`
	Token        Token              `json:"token"`
	CatalogID    *catalog.CatalogID `json:"catalog_id,omitempty"`
	ExpiresAt    *time.Time         `json:"expires_at,omitempty"`
	MaxDownloads *int               `json:"max_downloads,omitempty"`
	Downloads    int                `json:"downloads"`
	CreatedAt    time.Time          `json:"created_at"`
	// ContentUpdatedAt — версия содержимого: из неё считаются ModTime и ETag
	// превью. Меняется только при перезаписи байтов; переименование и перенос
	// её не трогают, иначе кеш превью сбрасывался бы без причины.
	ContentUpdatedAt time.Time `json:"content_updated_at"`
}

func NewFileShare(ownerID, fileName, contentType string, size int64, storagePath string, catalogID *catalog.CatalogID, expiresAt *time.Time, maxDownloads *int) *FileShare {
	now := time.Now()
	return &FileShare{
		ID:           newID(),
		OwnerID:      ownerID,
		FileName:     fileName,
		Size:         size,
		ContentType:  contentType,
		StoragePath:  storagePath,
		Token:        newToken(),
		CatalogID:    catalogID,
		ExpiresAt:    expiresAt,
		MaxDownloads: maxDownloads,
		Downloads:    0,
		CreatedAt:    now,
		// Загрузка — это и есть первая запись содержимого.
		ContentUpdatedAt: now,
	}
}

func (f *FileShare) IsExpired() bool {
	return f.ExpiresAt != nil && time.Now().After(*f.ExpiresAt)
}

func (f *FileShare) IsDownloadable() bool {
	if f.IsExpired() {
		return false
	}
	if f.MaxDownloads != nil && f.Downloads >= *f.MaxDownloads {
		return false
	}
	return true
}

func newID() FileShareID {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return FileShareID(fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:]))
}

func newToken() Token {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return Token(fmt.Sprintf("%x", b))
}
