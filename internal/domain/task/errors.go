package task

import "errors"

// ErrNotFound задачи нет либо она принадлежит другому пользователю —
// снаружи эти случаи неразличимы (защита от IDOR).
var ErrNotFound = errors.New("task not found")
