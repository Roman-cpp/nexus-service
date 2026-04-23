package clipboard

import "errors"

var (
	ErrNotFound       = errors.New("clipboard not found")
	ErrInvalidMessage = errors.New("invalid message")
)
