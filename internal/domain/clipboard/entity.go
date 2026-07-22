package clipboard

import (
	"crypto/rand"
	"fmt"
	"time"
)

// ClipboardID идентификатор записи буфера обмена
type ClipboardID string

// Clipboard представляет запись буфера обмена (агрегат)
type Clipboard struct {
	ID        ClipboardID `json:"id"`
	OwnerID   string      `json:"owner_id"`
	Message   string      `json:"message"`
	CreatedAt time.Time   `json:"created_at"`
	UpdatedAt time.Time   `json:"updated_at"`
}

// NewClipboard создает новую запись буфера обмена
func NewClipboard(ownerID, message string) *Clipboard {
	return &Clipboard{
		ID:        newID(),
		OwnerID:   ownerID,
		Message:   message,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}
}

func newID() ClipboardID {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return ClipboardID(fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:]))
}
