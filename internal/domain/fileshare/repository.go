package fileshare

import (
	"context"

	"nexus/pkg/pagination"
)

type Repository interface {
	Save(ctx context.Context, f *FileShare) error
	GetByID(ctx context.Context, id FileShareID) (*FileShare, error)
	GetByToken(ctx context.Context, token Token) (*FileShare, error)
	List(ctx context.Context, p pagination.Params) (*pagination.Result[*FileShare], error)
	IncrementDownloads(ctx context.Context, id FileShareID) error
	Delete(ctx context.Context, id FileShareID) error
}
