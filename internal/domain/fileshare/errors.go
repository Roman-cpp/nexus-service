package fileshare

import "errors"

var (
	ErrNotFound             = errors.New("fileshare: not found")
	ErrExpired              = errors.New("fileshare: link expired")
	ErrDownloadLimitReached = errors.New("fileshare: download limit reached")
	ErrFileTooLarge         = errors.New("fileshare: file too large")
	ErrInvalidFileName      = errors.New("fileshare: invalid file name")
	ErrPreviewUnsupported   = errors.New("fileshare: preview is not supported for this content type")
)
