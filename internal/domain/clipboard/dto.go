package clipboard

import (
	"errors"

	"nexus/pkg/validation"
)

type CreateDTO struct {
	Message string `field:"message" validate:"required"`
}

type UpdateDTO struct {
	Message string `field:"message" validate:"required"`
}

func (dto CreateDTO) Validate() error {
	return messageError(validation.Struct(dto))
}

func (dto UpdateDTO) Validate() error {
	return messageError(validation.Struct(dto))
}

// messageError переводит ошибку валидации в доменную: обработчик буфера
// разбирает sentinel-ошибки, а не details полей. Поле в структуре одно,
// поэтому любая ошибка тега — про него.
func messageError(err error) error {
	var fields validation.Errors
	if !errors.As(err, &fields) {
		return err
	}
	return ErrInvalidMessage
}
