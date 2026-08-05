package note

import "errors"

// ErrNotFound заметки нет либо она принадлежит другому пользователю —
// снаружи эти случаи неразличимы (защита от IDOR и от перебора id).
var ErrNotFound = errors.New("note not found")
