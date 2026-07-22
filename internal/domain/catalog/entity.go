package catalog

import (
	"crypto/rand"
	"fmt"
	"time"
)

// CatalogID идентификатор каталога
type CatalogID string

// Catalog представляет каталог (папку) файлового хранилища
type Catalog struct {
	ID        CatalogID  `json:"id"`
	OwnerID   string     `json:"owner_id"`
	Name      string     `json:"name"`
	ParentID  *CatalogID `json:"parent_id,omitempty"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
}

// NewCatalog создает новый каталог
func NewCatalog(ownerID, name string, parentID *CatalogID) *Catalog {
	return &Catalog{
		ID:        CatalogID(newID()),
		OwnerID:   ownerID,
		Name:      name,
		ParentID:  parentID,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}
}

func newID() CatalogID {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return CatalogID(fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:]))
}
