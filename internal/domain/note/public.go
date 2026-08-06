package note

import "time"

// PublicNote проекция заметки для публичной ссылки. Отдельный тип, а не Note
// с json:"-" на лишних полях: любое поле, добавленное в агрегат потом (папка,
// напоминание, теги), утекло бы наружу само собой. Здесь — только то, что
// опубликовано осознанно.
//
// ID и ShareToken в ответе не нужны: получатель уже пришел по токену, а id
// заметки — ключ приватных эндпоинтов, наружу ему незачем.
type PublicNote struct {
	Title     string    `json:"title"`
	Content   string    `json:"content"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Public собирает проекцию для отдачи по публичной ссылке.
func (n *Note) Public() *PublicNote {
	return &PublicNote{
		Title:     n.Title,
		Content:   n.Content,
		UpdatedAt: n.UpdatedAt,
	}
}
