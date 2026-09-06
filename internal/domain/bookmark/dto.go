package bookmark

import (
	"errors"
	"strings"

	"nexus/pkg/validation"
)

type CreateDTO struct {
	URL         string `field:"url" validate:"http_url"`
	Title       string `field:"title" validate:"notblank"`
	Description string
	GroupID     *GroupID
	TagNames    []string
}

type UpdateDTO struct {
	URL         string `field:"url" validate:"http_url"`
	Title       string `field:"title" validate:"notblank"`
	Description string
	GroupID     *GroupID
	TagNames    []string
}

type CreateGroupDTO struct {
	Name string `field:"name" validate:"notblank"`
}

type UpdateGroupDTO struct {
	Name string `field:"name" validate:"notblank"`
}

type CreateTagDTO struct {
	Name string `field:"name" validate:"notblank"`
}

func (dto CreateDTO) Validate() error {
	return domainError(validation.Struct(dto))
}

func (dto UpdateDTO) Validate() error {
	return domainError(validation.Struct(dto))
}

func (dto CreateGroupDTO) Validate() error {
	return domainError(validation.Struct(dto))
}

func (dto UpdateGroupDTO) Validate() error {
	return domainError(validation.Struct(dto))
}

func (dto CreateTagDTO) Validate() error {
	return domainError(validation.Struct(dto))
}

// NormalizeTagName приводит имя тега к каноническому виду
func NormalizeTagName(name string) string {
	return strings.ToLower(strings.TrimSpace(name))
}

// domainError переводит ошибку валидации в доменную: обработчик закладок
// разбирает sentinel-ошибки, а не details полей. Поля проверяются в порядке
// объявления, поэтому первая ошибка и определяет причину.
func domainError(err error) error {
	var fields validation.Errors
	if !errors.As(err, &fields) {
		return err
	}

	switch fields[0].Path {
	case "url":
		return ErrInvalidURL
	case "title":
		return ErrInvalidTitle
	case "name":
		return ErrInvalidName
	}
	return err
}
