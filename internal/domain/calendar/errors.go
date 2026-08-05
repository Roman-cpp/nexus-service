package calendar

import "errors"

// ErrNotFound на этот день замечания нет либо оно принадлежит другому
// пользователю — снаружи эти случаи неразличимы (защита от IDOR).
var ErrNotFound = errors.New("calendar note not found")
