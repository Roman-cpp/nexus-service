package clipboard

import "time"

// ClipboardID идентификатор записи буфера обмена
type ClipboardID string

// Clipboard представляет запись буфера обмена (агрегат)
type Clipboard struct {
	ID        ClipboardID `json:"id"`
	Message   string      `json:"message"`
	CreatedAt time.Time   `json:"created_at"`
	UpdatedAt time.Time   `json:"updated_at"`
}

// NewClipboard создает новую запись буфера обмена
func NewClipboard(message string) *Clipboard {
	return &Clipboard{
		Message:   message,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}
}
