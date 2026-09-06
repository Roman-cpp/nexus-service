package catalog

import (
	"errors"
	"strings"

	"nexus/pkg/validation"
)

// CreateDTO параметры создания каталога
type CreateDTO struct {
	Name     string `field:"name" validate:"notblank"`
	ParentID *CatalogID
}

// UpdateDTO частичное изменение каталога: переименование и/или перенос
// к другому родителю. Вложенное содержимое не трогается — подкаталоги и
// файлы ссылаются на родителя по идентификатору, поэтому всё поддерево
// переезжает вместе с каталогом само собой.
type UpdateDTO struct {
	// Name nil — имя не меняется (omitnil, а не omitempty: пустое имя
	// передали осознанно, и это ошибка; required у указателя проверяет сам
	// указатель, поэтому пустую строку ловит notblank)
	Name *string `field:"name" validate:"omitnil,notblank"`
	// Move true — каталог переезжает к ParentID; ParentID при этом nil
	// означает корень хранилища
	Move     bool
	ParentID *CatalogID
}

// Normalize приводит имя к виду, в котором оно хранится.
func (dto *CreateDTO) Normalize() {
	dto.Name = strings.TrimSpace(dto.Name)
}

func (dto CreateDTO) Validate() error {
	return nameError(validation.Struct(dto))
}

func (dto *UpdateDTO) Normalize() {
	if dto.Name != nil {
		name := strings.TrimSpace(*dto.Name)
		dto.Name = &name
	}
}

func (dto UpdateDTO) Validate() error {
	// правило про несколько полей сразу тегом не выражается
	if dto.Name == nil && !dto.Move {
		return ErrEmptyUpdate
	}
	return nameError(validation.Struct(dto))
}

// nameError переводит ошибку валидации в доменную: обработчик каталогов
// разбирает sentinel-ошибки, а не details полей. Тегами проверяется только
// имя, поэтому любая ошибка — про него.
func nameError(err error) error {
	var fields validation.Errors
	if !errors.As(err, &fields) {
		return err
	}
	return ErrInvalidName
}
