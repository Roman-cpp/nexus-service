package task

import (
	"fmt"
	"strings"

	"nexus/pkg/validation"
)

const (
	titleMaxLen       = 200
	descriptionMaxLen = 2000
)

type CreateDTO struct {
	Title       string
	Description string
	// Status nil — поле не передано, статус по умолчанию todo
	Status *Status
}

// UpdateDTO частичное обновление: nil — поле не передано и не меняется,
// непустой указатель перезаписывает значение целиком. Пустая строка в
// Description — это очистка описания, а не «не менять».
type UpdateDTO struct {
	Title       *string
	Description *string
	Status      *Status
}

// ParseStatus разбирает статус из тела запроса или query-параметра.
func ParseStatus(raw string) (Status, error) {
	s := Status(raw)
	if !s.Valid() {
		return "", statusError()
	}
	return s, nil
}

// Normalize приводит поля к виду, в котором они хранятся: без управляющих
// символов и без пробелов по краям. Вызывается до Validate — длина проверяется
// уже по нормализованному значению.
func (dto *CreateDTO) Normalize() {
	dto.Title = normalizeText(dto.Title)
	dto.Description = normalizeText(dto.Description)
	if dto.Status == nil {
		s := StatusTodo
		dto.Status = &s
	}
}

func (dto CreateDTO) Validate() error {
	if err := validateTitle(dto.Title); err != nil {
		return err
	}
	if err := validateDescription(dto.Description); err != nil {
		return err
	}
	if dto.Status == nil || !dto.Status.Valid() {
		return statusError()
	}
	return nil
}

func (dto *UpdateDTO) Normalize() {
	if dto.Title != nil {
		title := normalizeText(*dto.Title)
		dto.Title = &title
	}
	if dto.Description != nil {
		description := normalizeText(*dto.Description)
		dto.Description = &description
	}
}

func (dto UpdateDTO) Validate() error {
	if dto.Title == nil && dto.Description == nil && dto.Status == nil {
		return validation.New("body", "Нужно передать хотя бы одно поле: title, description, status")
	}
	if dto.Title != nil {
		if err := validateTitle(*dto.Title); err != nil {
			return err
		}
	}
	if dto.Description != nil {
		if err := validateDescription(*dto.Description); err != nil {
			return err
		}
	}
	if dto.Status != nil && !dto.Status.Valid() {
		return statusError()
	}
	return nil
}

func normalizeText(s string) string {
	return strings.TrimSpace(validation.StripControl(s))
}

func validateTitle(title string) error {
	switch n := validation.Length(title); {
	case n == 0:
		return validation.New("title", "Заголовок обязателен")
	case n > titleMaxLen:
		return validation.New("title", fmt.Sprintf("Максимум %d символов", titleMaxLen))
	}
	return nil
}

func validateDescription(description string) error {
	if validation.Length(description) > descriptionMaxLen {
		return validation.New("description", fmt.Sprintf("Максимум %d символов", descriptionMaxLen))
	}
	return nil
}

func statusError() error {
	return validation.New("status", fmt.Sprintf("Допустимые значения: %s, %s, %s",
		StatusTodo, StatusInProgress, StatusDone))
}
