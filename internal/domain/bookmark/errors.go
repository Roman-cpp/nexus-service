package bookmark

import "errors"

var (
	ErrNotFound      = errors.New("bookmark not found")
	ErrGroupNotFound = errors.New("bookmark group not found")
	ErrTagNotFound   = errors.New("tag not found")
	ErrInvalidURL    = errors.New("invalid url")
	ErrInvalidTitle  = errors.New("invalid title")
	ErrInvalidName   = errors.New("invalid name")
	ErrNameTaken     = errors.New("name already taken")
)
