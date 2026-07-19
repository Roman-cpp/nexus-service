package fileshare

import (
	"context"

	"nexus/pkg/pagination"
)

type Service interface {
	Upload(ctx context.Context, dto *UploadDTO) (*FileShare, error)
	Download(ctx context.Context, token Token) (*DownloadResult, error)
	GetByID(ctx context.Context, id FileShareID) (*FileShare, error)
	List(ctx context.Context, filter Filter, p pagination.Params) (*pagination.Result[*FileShare], error)
	Delete(ctx context.Context, id FileShareID) error
}
