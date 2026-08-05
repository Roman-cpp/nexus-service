package fileshare

import "errors"

var (
	ErrNotFound             = errors.New("fileshare: not found")
	ErrExpired              = errors.New("fileshare: link expired")
	ErrDownloadLimitReached = errors.New("fileshare: download limit reached")
	ErrFileTooLarge         = errors.New("fileshare: file too large")
	ErrEmptyFile            = errors.New("fileshare: file is empty")
	ErrInvalidFileName      = errors.New("fileshare: invalid file name")
	ErrEmptyUpdate          = errors.New("fileshare: nothing to update")
	ErrPreviewUnsupported   = errors.New("fileshare: preview is not supported for this content type")
)
