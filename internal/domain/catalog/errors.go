package catalog

import "errors"

var (
	ErrNotFound        = errors.New("catalog: not found")
	ErrNameTaken       = errors.New("catalog: name already taken")
	ErrInvalidName     = errors.New("catalog: invalid name")
	ErrCatalogNotEmpty = errors.New("catalog: not empty")
	ErrCyclicParent    = errors.New("catalog: cyclic parent reference")
	ErrEmptyUpdate     = errors.New("catalog: nothing to update")
)
