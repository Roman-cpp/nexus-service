package fileshare

import (
	"context"

	"nexus/pkg/pagination"
)

type Service interface {
	Upload(ctx context.Context, ownerID string, dto *UploadDTO) (*FileShare, error)
	Download(ctx context.Context, token Token) (*DownloadResult, error)
	Preview(ctx context.Context, token Token) (*PreviewResult, error)
	GetByID(ctx context.Context, ownerID string, id FileShareID) (*FileShare, error)
	List(ctx context.Context, ownerID string, filter Filter, p pagination.Params) (*pagination.Result[*FileShare], error)
	Update(ctx context.Context, ownerID string, id FileShareID, dto UpdateDTO) (*FileShare, error)
	UpdateContent(ctx context.Context, ownerID string, id FileShareID, dto *UpdateContentDTO) (*FileShare, error)
	Delete(ctx context.Context, ownerID string, id FileShareID) error
}
