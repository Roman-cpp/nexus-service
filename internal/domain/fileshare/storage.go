package fileshare

import (
	"context"
	"io"
)

type Storage interface {
	Put(ctx context.Context, path string, r io.Reader) error
	// Возвращает io.ReadSeekCloser: предпросмотр отдаётся через
	// http.ServeContent, которому нужен Seek для Range-запросов.
	// Реализация поверх S3 должна эмулировать Seek ранжированными GET.
	Get(ctx context.Context, path string) (io.ReadSeekCloser, error)
	Delete(ctx context.Context, path string) error
}
