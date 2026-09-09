package storage

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/feature/s3/manager"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
)

// S3Config параметры подключения к S3-совместимому хранилищу (MinIO и т.п.).
type S3Config struct {
	Endpoint  string
	Region    string
	Bucket    string
	AccessKey string
	SecretKey string
	// UsePathStyle — MinIO и большинство self-hosted S3 адресуют бакет путём
	// (http://host:9000/bucket/key), а не поддоменом (http://bucket.host) —
	// поддомен потребовал бы wildcard-DNS под каждый бакет, чего в докере нет.
	UsePathStyle bool
}

// S3Storage реализует fileshare.Storage поверх S3 API.
type S3Storage struct {
	client   *s3.Client
	uploader *manager.Uploader
	bucket   string
}

func NewS3Storage(ctx context.Context, cfg S3Config) (*S3Storage, error) {
	// Регион и креды заданы явно, поэтому LoadDefaultConfig не идет за ними
	// ни в окружение, ни в IMDS — их разрешение тут не участвует.
	awsCfg, err := awsconfig.LoadDefaultConfig(ctx,
		awsconfig.WithRegion(cfg.Region),
		awsconfig.WithCredentialsProvider(
			credentials.NewStaticCredentialsProvider(cfg.AccessKey, cfg.SecretKey, ""),
		),
	)
	if err != nil {
		return nil, fmt.Errorf("s3 storage: load config: %w", err)
	}

	client := s3.NewFromConfig(awsCfg, func(o *s3.Options) {
		if cfg.Endpoint != "" {
			o.BaseEndpoint = aws.String(cfg.Endpoint)
		}
		o.UsePathStyle = cfg.UsePathStyle
	})

	s := &S3Storage{
		client:   client,
		uploader: manager.NewUploader(client),
		bucket:   cfg.Bucket,
	}

	if err := s.ensureBucket(ctx); err != nil {
		return nil, err
	}

	return s, nil
}

// ensureBucket создает бакет, если его еще нет: хранилище готово к работе
// сразу после старта, без отдельного шага провижининга бакета руками.
func (s *S3Storage) ensureBucket(ctx context.Context) error {
	_, err := s.client.CreateBucket(ctx, &s3.CreateBucketInput{Bucket: aws.String(s.bucket)})
	if err == nil {
		return nil
	}

	var exists *types.BucketAlreadyExists
	var owned *types.BucketAlreadyOwnedByYou
	if errors.As(err, &exists) || errors.As(err, &owned) {
		return nil
	}

	return fmt.Errorf("s3 storage: ensure bucket %q: %w", s.bucket, err)
}

// Put грузит объект через Uploader, а не голым PutObject: тело апload'а —
// произвольный io.Reader (например, часть multipart-формы), не обязательно
// seekable, а Uploader сам решает — одним запросом или multipart'ом.
func (s *S3Storage) Put(ctx context.Context, path string, r io.Reader) error {
	_, err := s.uploader.Upload(ctx, &s3.PutObjectInput{
		Bucket: aws.String(s.bucket),
		Key:    aws.String(path),
		Body:   r,
	})
	if err != nil {
		return fmt.Errorf("s3 storage: put %q: %w", path, err)
	}
	return nil
}

// Get сразу узнает размер объекта (HeadObject) — он нужен эмуляции Seek у
// возвращаемого ридера, а заодно раньше ловит «объекта нет», не откладывая
// это до первого Read.
func (s *S3Storage) Get(ctx context.Context, path string) (io.ReadSeekCloser, error) {
	head, err := s.client.HeadObject(ctx, &s3.HeadObjectInput{
		Bucket: aws.String(s.bucket),
		Key:    aws.String(path),
	})
	if err != nil {
		return nil, fmt.Errorf("s3 storage: head %q: %w", path, err)
	}

	size := int64(0)
	if head.ContentLength != nil {
		size = *head.ContentLength
	}

	return &s3ReadSeeker{ctx: ctx, client: s.client, bucket: s.bucket, key: path, size: size}, nil
}

func (s *S3Storage) Delete(ctx context.Context, path string) error {
	_, err := s.client.DeleteObject(ctx, &s3.DeleteObjectInput{
		Bucket: aws.String(s.bucket),
		Key:    aws.String(path),
	})
	if err != nil {
		return fmt.Errorf("s3 storage: delete %q: %w", path, err)
	}
	return nil
}

// s3ReadSeeker эмулирует io.ReadSeekCloser поверх S3 GetObject — точно так,
// как и требует комментарий у fileshare.Storage.Get: настоящего Seek у
// HTTP-потока нет, поэтому Seek только запоминает целевую позицию, а
// следующий за ним Read лениво открывает новый ranged GetObject с этой
// позиции. Для того, как этим ридером пользуется http.ServeContent (не
// более одного Seek подряд перед серией Read), это ровно один сетевой
// запрос на обслуживание одного Range — и ни одного, если Read вообще не
// понадобился (see also Download: он тоже забирает Get() и сразу же читает
// его целиком).
type s3ReadSeeker struct {
	ctx    context.Context
	client *s3.Client
	bucket string
	key    string
	size   int64

	pos  int64
	body io.ReadCloser // nil — поток еще не открыт с текущей pos
}

func (r *s3ReadSeeker) Seek(offset int64, whence int) (int64, error) {
	var target int64
	switch whence {
	case io.SeekStart:
		target = offset
	case io.SeekCurrent:
		target = r.pos + offset
	case io.SeekEnd:
		target = r.size + offset
	default:
		return 0, fmt.Errorf("s3 storage: seek %q: invalid whence %d", r.key, whence)
	}
	if target < 0 {
		return 0, fmt.Errorf("s3 storage: seek %q: negative position", r.key)
	}

	if target != r.pos {
		if err := r.closeBody(); err != nil {
			return 0, err
		}
		r.pos = target
	}
	return r.pos, nil
}

func (r *s3ReadSeeker) Read(p []byte) (int, error) {
	if r.pos >= r.size {
		return 0, io.EOF
	}

	if r.body == nil {
		out, err := r.client.GetObject(r.ctx, &s3.GetObjectInput{
			Bucket: aws.String(r.bucket),
			Key:    aws.String(r.key),
			Range:  aws.String(fmt.Sprintf("bytes=%d-", r.pos)),
		})
		if err != nil {
			return 0, fmt.Errorf("s3 storage: get %q at %d: %w", r.key, r.pos, err)
		}
		r.body = out.Body
	}

	n, err := r.body.Read(p)
	r.pos += int64(n)
	return n, err
}

func (r *s3ReadSeeker) Close() error {
	return r.closeBody()
}

func (r *s3ReadSeeker) closeBody() error {
	if r.body == nil {
		return nil
	}
	err := r.body.Close()
	r.body = nil
	return err
}
