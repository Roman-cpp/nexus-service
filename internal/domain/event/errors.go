package event

import "errors"

var (
	// ErrNotFound мероприятия нет либо оно принадлежит другому пользователю —
	// снаружи эти случаи неразличимы (защита от IDOR и от перебора id).
	ErrNotFound = errors.New("event not found")
	// ErrEmptyUpdate в PATCH не пришло ни одного поля.
	ErrEmptyUpdate = errors.New("event: nothing to update")
)
