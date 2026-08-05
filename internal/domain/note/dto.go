package note

import (
	"fmt"
	"strings"

	"nexus/pkg/validation"
)

const (
	titleMaxLen   = 200
	contentMaxLen = 100000
)

// CreateDTO оба поля опциональны: отсутствующее трактуется как пустая строка.
type CreateDTO struct {
	Title   string
	Content string
}

// UpdateDTO частичное обновление: nil — поле не передано и не меняется,
// непустой указатель перезаписывает значение целиком. Пустая строка в Title —
// это очистка заголовка, а не «не менять».
type UpdateDTO struct {
	Title   *string
	Content *string
}

// Normalize приводит поля к виду, в котором они хранятся. Заголовок тримится,
// текст — нет: фронт показывает content.length в подвале редактора, и подчистка
// текста сервером дала бы расхождение с тем, что видит пользователь.
func (dto *CreateDTO) Normalize() {
	dto.Title = normalizeTitle(dto.Title)
	dto.Content = normalizeContent(dto.Content)
}

func (dto CreateDTO) Validate() error {
	if err := validateTitle(dto.Title); err != nil {
		return err
	}
	return validateContent(dto.Content)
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
	if dto.Title == nil && dto.Content == nil {
		return validation.New("body", "Нужно передать хотя бы одно поле: title, content")
	}
	if dto.Title != nil {
		if err := validateTitle(*dto.Title); err != nil {
			return err
		}
	}
	if dto.Content != nil {
		return validateContent(*dto.Content)
	}
	return nil
}

func normalizeTitle(title string) string {
	return strings.TrimSpace(validation.StripControl(title))
}

func normalizeContent(content string) string {
	return validation.StripControl(content)
}

func validateTitle(title string) error {
	if validation.Length(title) > titleMaxLen {
		return validation.New("title", fmt.Sprintf("Максимум %d символов", titleMaxLen))
	}
	return nil
}

func validateContent(content string) error {
	if validation.Length(content) > contentMaxLen {
		return validation.New("content", fmt.Sprintf("Максимум %d символов", contentMaxLen))
	}
	return nil
}
