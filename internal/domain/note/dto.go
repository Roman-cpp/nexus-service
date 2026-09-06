package note

import (
	"strings"

	"nexus/pkg/validation"
)

// CreateDTO оба поля опциональны: отсутствующее трактуется как пустая строка.
type CreateDTO struct {
	Title   string `field:"title" validate:"max=200"`
	Content string `field:"content" validate:"max=100000"`
}

// UpdateDTO частичное обновление: nil — поле не передано и не меняется,
// непустой указатель перезаписывает значение целиком. Пустая строка в Title —
// это очистка заголовка, а не «не менять», поэтому omitnil, а не omitempty:
// первый пропускает только nil, второй пропустил бы и пустую строку.
type UpdateDTO struct {
	Title   *string `field:"title" validate:"omitnil,max=200"`
	Content *string `field:"content" validate:"omitnil,max=100000"`
}

// Normalize приводит поля к виду, в котором они хранятся. Заголовок тримится,
// текст — нет: фронт показывает content.length в подвале редактора, и подчистка
// текста сервером дала бы расхождение с тем, что видит пользователь.
func (dto *CreateDTO) Normalize() {
	dto.Title = normalizeTitle(dto.Title)
	dto.Content = normalizeContent(dto.Content)
}

func (dto CreateDTO) Validate() error {
	return validation.Struct(dto)
}

func (dto *UpdateDTO) Normalize() {
	if dto.Title != nil {
		title := normalizeTitle(*dto.Title)
		dto.Title = &title
	}
	if dto.Content != nil {
		content := normalizeContent(*dto.Content)
		dto.Content = &content
	}
}

func (dto UpdateDTO) Validate() error {
	// правило про несколько полей сразу тегом не выражается
	if dto.Title == nil && dto.Content == nil {
		return validation.New("body", "Нужно передать хотя бы одно поле: title, content")
	}
	return validation.Struct(dto)
}

func normalizeTitle(title string) string {
	return strings.TrimSpace(validation.StripControl(title))
}

func normalizeContent(content string) string {
	return validation.StripControl(content)
}
