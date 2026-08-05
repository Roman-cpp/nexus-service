package note

import (
	"crypto/rand"
	"fmt"
	"time"
)

// NoteID идентификатор заметки
type NoteID string

// Note заметка пользователя (агрегат). Content — тело в Markdown, хранится и
// отдается как plain text: рендер и экранирование — ответственность фронта.
// OwnerID в payload не уходит: владелец всегда берется из сессии.
type Note struct {
	ID        NoteID    `json:"id"`
	OwnerID   string    `json:"-"`
	Title     string    `json:"title"`
	Content   string    `json:"content"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// NewNote создает заметку. Пустые заголовок и текст допустимы: «+ Новая» на
// фронте создает заметку до того, как пользователь что-либо ввел.
func NewNote(ownerID, title, content string) *Note {
	now := time.Now().UTC()
	return &Note{
		ID:        newID(),
		OwnerID:   ownerID,
		Title:     title,
		Content:   content,
		CreatedAt: now,
		UpdatedAt: now,
	}
}

func newID() NoteID {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return NoteID(fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:]))
}
