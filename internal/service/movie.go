package service

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"time"

	"nexus/internal/domain/movie"
	"nexus/pkg/validation"
)

// MovieService бизнес-логика фильмов: нормализация и проверка карточки,
// постер в хранилище.
type MovieService struct {
	repo    movie.Repository
	storage movie.Storage
	now     func() time.Time
}

func NewMovieService(repo movie.Repository, storage movie.Storage) *MovieService {
	return &MovieService{repo: repo, storage: storage, now: time.Now}
}

func (s *MovieService) List(ctx context.Context, ownerID string, filter movie.ListFilter) ([]*movie.Movie, error) {
	return s.repo.List(ctx, ownerID, filter)
}

func (s *MovieService) Get(ctx context.Context, ownerID string, id movie.ID) (*movie.Movie, error) {
	return s.repo.Get(ctx, ownerID, id)
}

func (s *MovieService) Create(ctx context.Context, ownerID string, dto movie.CreateDTO) (*movie.Movie, error) {
	dto.Normalize()
	if err := dto.Validate(); err != nil {
		return nil, err
	}
	m := movie.New(ownerID, dto)
	if err := s.repo.Create(ctx, m); err != nil {
		return nil, err
	}
	logMovie("created", ownerID, string(m.ID))
	return m, nil
}

func (s *MovieService) Update(ctx context.Context, ownerID string, id movie.ID, dto movie.UpdateDTO) (*movie.Movie, error) {
	dto.Normalize()
	if err := dto.Validate(); err != nil {
		return nil, err
	}
	m, err := s.repo.Get(ctx, ownerID, id)
	if err != nil {
		return nil, err
	}
	if dto.Title != nil {
		m.Title = *dto.Title
	}
	if dto.Description != nil {
		m.Description = *dto.Description
	}
	if dto.Links != nil {
		m.Links = *dto.Links
	}
	if dto.Status != nil {
		m.Status = *dto.Status
	}
	if dto.Year.Set {
		m.Year = dto.Year.Value
	}
	m.UpdatedAt = time.Now().UTC()
	if err := s.repo.Update(ctx, m); err != nil {
		return nil, err
	}
	logMovie("updated", ownerID, string(m.ID))
	return m, nil
}

// Delete идемпотентен, как у библиотеки и музыки: фронт удаляет оптимистично.
func (s *MovieService) Delete(ctx context.Context, ownerID string, id movie.ID) error {
	key, err := s.repo.Delete(ctx, ownerID, id)
	if errors.Is(err, movie.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if key != nil {
		s.deleteObject(ctx, *key)
	}
	logMovie("deleted", ownerID, string(id))
	return nil
}

// SetPoster ставит постер вместо прежнего. Тип определяется по
// содержимому: в хранилище не должно попасть ничего, кроме картинки. Клиент
// заранее ужимает постер, так что хватает общих пределов readImage.
func (s *MovieService) SetPoster(ctx context.Context, ownerID string, id movie.ID, r io.Reader) (*movie.Movie, error) {
	m, err := s.repo.Get(ctx, ownerID, id)
	if err != nil {
		return nil, err
	}
	data, format, problem, err := readImage(r)
	if err != nil {
		return nil, err
	}
	if problem != "" {
		return nil, validation.New("poster", "Постер: "+problem)
	}

	version := s.now().UnixMilli()
	if version <= m.PosterVersion {
		version = m.PosterVersion + 1
	}
	// версия в ключе: новый постер — новый объект, а старый удаляется
	// после того, как база уже указывает на новый
	key := fmt.Sprintf("movies/%s/%s/%d.%s", ownerID, id, version, format)
	if err := s.storage.Put(ctx, key, bytes.NewReader(data)); err != nil {
		return nil, err
	}
	if err := s.repo.SetPoster(ctx, ownerID, id, &key, version); err != nil {
		s.deleteObject(ctx, key)
		return nil, err
	}
	if m.PosterKey != nil {
		s.deleteObject(ctx, *m.PosterKey)
	}
	m.PosterKey, m.PosterVersion = &key, version
	logMovie("poster set", ownerID, string(id))
	return m, nil
}

// DeletePoster убирает постер. Идемпотентно.
func (s *MovieService) DeletePoster(ctx context.Context, ownerID string, id movie.ID) (*movie.Movie, error) {
	m, err := s.repo.Get(ctx, ownerID, id)
	if err != nil {
		return nil, err
	}
	if m.PosterKey == nil {
		return m, nil
	}
	if err := s.repo.SetPoster(ctx, ownerID, id, nil, 0); err != nil {
		return nil, err
	}
	s.deleteObject(ctx, *m.PosterKey)
	m.PosterKey, m.PosterVersion = nil, 0
	logMovie("poster deleted", ownerID, string(id))
	return m, nil
}

// Poster открывает постер на чтение; тип — по расширению ключа, которое
// выбрано по содержимому.
func (s *MovieService) Poster(ctx context.Context, ownerID string, id movie.ID) (io.ReadSeekCloser, string, *movie.Movie, error) {
	m, err := s.repo.Get(ctx, ownerID, id)
	if err != nil {
		return nil, "", nil, err
	}
	if m.PosterKey == nil {
		return nil, "", nil, movie.ErrNoPoster
	}
	rc, err := s.storage.Get(ctx, *m.PosterKey)
	if err != nil {
		return nil, "", nil, err
	}
	return rc, imageContentType(*m.PosterKey), m, nil
}

func (s *MovieService) deleteObject(ctx context.Context, key string) {
	if err := s.storage.Delete(context.WithoutCancel(ctx), key); err != nil {
		log.Printf("movie poster: orphaned storage object: %v", err)
	}
}

// logMovie — модифицирующие операции. Названия фильмов в лог не идут.
func logMovie(action, ownerID, movieID string) {
	log.Printf("movie %s owner_id=%s movie_id=%s", action, ownerID, movieID)
}
