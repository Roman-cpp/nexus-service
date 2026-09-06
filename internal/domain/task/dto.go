package task

import (
	"strings"

	"nexus/pkg/validation"
)

// statusRule перечисление статусов для валидатора. Константу в тег validate
// не подставить — параметры там литералы, поэтому то же перечисление стоит
// в тегах Status у DTO ниже.
const statusRule = "oneof=todo in_progress done"

type CreateDTO struct {
	Title       string `field:"title" validate:"required,max=200" msg:"required=Заголовок обязателен"`
	Description string `field:"description" validate:"max=2000"`
	// Status nil — поле не передано; Normalize подставит статус по умолчанию
	Status *Status `field:"status" validate:"required,oneof=todo in_progress done"`
}

// UpdateDTO частичное обновление: nil — поле не передано и не меняется,
// непустой указатель перезаписывает значение целиком. Пустая строка в
// Description — это очистка описания, а не «не менять», поэтому omitnil,
// а не omitempty: первый пропускает только nil, второй пропустил бы и
// пустую строку.
type UpdateDTO struct {
	Title       *string `field:"title" validate:"omitnil,notblank,max=200" msg:"notblank=Заголовок обязателен"`
	Description *string `field:"description" validate:"omitnil,max=2000"`
	Status      *Status `field:"status" validate:"omitnil,oneof=todo in_progress done"`
}

// ParseStatus разбирает статус из тела запроса или query-параметра.
func ParseStatus(raw string) (Status, error) {
	if err := validation.Var(raw, "status", statusRule); err != nil {
		return "", err
	}
	return Status(raw), nil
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
	return validation.Struct(dto)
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
	// правило про несколько полей сразу тегом не выражается
	if dto.Title == nil && dto.Description == nil && dto.Status == nil {
		return validation.New("body", "Нужно передать хотя бы одно поле: title, description, status")
	}
	return validation.Struct(dto)
}

func normalizeText(s string) string {
	return strings.TrimSpace(validation.StripControl(s))
}
