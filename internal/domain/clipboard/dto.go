package clipboard

type CreateDTO struct {
	Message string
}

type UpdateDTO struct {
	Message string
}

func (dto CreateDTO) Validate() error {
	if dto.Message == "" {
		return ErrInvalidMessage
	}
	return nil
}

func (dto UpdateDTO) Validate() error {
	if dto.Message == "" {
		return ErrInvalidMessage
	}
	return nil
}
