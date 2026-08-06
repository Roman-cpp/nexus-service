package note

import (
	"crypto/rand"
	"fmt"
	"time"
)

// NoteID идентификатор заметки
type NoteID string

// ShareToken токен публичной ссылки. Собственный тип, а не string: не дает
// перепутать его с NoteID в сигнатурах репозитория и сервиса.
type ShareToken string

// Note заметка пользователя (агрегат). Content — тело в Markdown, хранится и
// отдается как plain text: рендер и экранирование — ответственность фронта.
// OwnerID в payload не уходит: владелец всегда берется из сессии.
type Note struct {
	ID      NoteID `json:"id"`
	OwnerID string `json:"-"`
	Title   string `json:"title"`
	Content string `json:"content"`
	// ShareToken непустой ⇒ заметку отдает публичный эндпоинт. omitempty:
	// у приватной заметки поля в JSON нет вовсе — фронт отличает «не
	// расшарена» по отсутствию, а не по пустой строке.
	ShareToken *ShareToken `json:"share_token,omitempty"`
	SharedAt   *time.Time  `json:"shared_at,omitempty"`
	CreatedAt  time.Time   `json:"created_at"`
	UpdatedAt  time.Time   `json:"updated_at"`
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

// Share выдает токен публичного доступа. Повторный вызов ничего не меняет:
// двойной клик по «Поделиться» не должен убивать уже разосланную ссылку.
func (n *Note) Share() {
	if n.ShareToken != nil {
		return
	}
	token := newShareToken()
	now := time.Now().UTC()
	n.ShareToken, n.SharedAt = &token, &now
}

// Unshare гасит ссылку безвозвратно: следующий Share выдаст другой токен,
// а старый URL останется 404 навсегда.
func (n *Note) Unshare() {
	n.ShareToken, n.SharedAt = nil, nil
}

// IsShared сообщает, доступна ли заметка по публичной ссылке.
func (n *Note) IsShared() bool {
	return n.ShareToken != nil
}

func newID() NoteID {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return NoteID(fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:]))
}

// newShareToken 16 байт из crypto/rand — перебор 128-битного пространства не
// рассматриваем. Формат тот же, что у токена файловой шары.
func newShareToken() ShareToken {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return ShareToken(fmt.Sprintf("%x", b))
}

// ShareTokenLen длина токена в символах: 16 байт в hex. Хендлер отсеивает по
// ней мусор до похода в базу, gateway — тем же числом в regex локации.
const ShareTokenLen = 32

// IsShareTokenFormat проверяет, что строка похожа на выданный нами токен.
func IsShareTokenFormat(s string) bool {
	if len(s) != ShareTokenLen {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}
