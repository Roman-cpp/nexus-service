package service

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log"
	"path"
	"sort"
	"strings"
	"time"

	"nexus/internal/domain/wiki"
	"nexus/pkg/validation"
)

// ── Вложения ────────────────────────────────────────────────────────────────

func (s *WikiService) ListAttachments(ctx context.Context, ownerID string, wikiID wiki.WikiID) ([]*wiki.Attachment, error) {
	if _, err := s.repo.GetWiki(ctx, ownerID, wikiID); err != nil {
		return nil, err
	}
	return s.repo.ListAttachments(ctx, ownerID, wikiID)
}

// UploadAttachment читает картинку целиком (до 10 МБ): тип проверяется по
// содержимому до того, как что-то попадет в хранилище.
func (s *WikiService) UploadAttachment(ctx context.Context, ownerID string, wikiID wiki.WikiID, fileName string, r io.Reader) (*wiki.Attachment, error) {
	name := wiki.AttachmentName(fileName)
	if err := wiki.ValidateAttachmentName(name); err != nil {
		return nil, validation.New("file", "Нужна картинка: .png, .jpg, .jpeg, .gif, .webp, .bmp или .svg")
	}
	if _, err := s.repo.GetWiki(ctx, ownerID, wikiID); err != nil {
		return nil, err
	}

	data, err := io.ReadAll(io.LimitReader(r, wiki.MaxAttachmentBytes+1))
	if err != nil {
		return nil, err
	}
	switch {
	case len(data) > wiki.MaxAttachmentBytes:
		return nil, wiki.ErrAttachmentTooLarge
	case len(data) == 0:
		return nil, validation.New("file", "Файл пустой")
	}
	contentType := wiki.SniffImage(name, data)
	if contentType == "" {
		return nil, validation.New("file", "Содержимое файла — не картинка "+strings.ToUpper(strings.TrimPrefix(path.Ext(name), ".")))
	}

	if err := s.checkQuota(ctx, ownerID, int64(len(data))); err != nil {
		return nil, err
	}

	existing, err := s.repo.ListAttachments(ctx, ownerID, wikiID)
	if err != nil {
		return nil, err
	}
	taken := make(map[string]bool, len(existing))
	for _, a := range existing {
		taken[strings.ToLower(a.Name)] = true
	}
	name = wiki.UniqueAttachmentName(name, taken)

	a := wiki.NewAttachment(ownerID, wikiID, name, contentType, int64(len(data)))
	if err := s.storage.Put(ctx, a.StorageKey, bytes.NewReader(data)); err != nil {
		return nil, err
	}
	if err := s.repo.CreateAttachment(ctx, a); err != nil {
		s.deleteObjects(ctx, a.StorageKey)
		return nil, err
	}
	logWikiAttachment("uploaded", ownerID, a)
	return a, nil
}

func (s *WikiService) OpenAttachment(ctx context.Context, ownerID string, wikiID wiki.WikiID, id wiki.AttachmentID) (*wiki.Attachment, io.ReadSeekCloser, error) {
	a, err := s.repo.GetAttachment(ctx, ownerID, wikiID, id)
	if err != nil {
		return nil, nil, err
	}
	rc, err := s.storage.Get(ctx, a.StorageKey)
	if err != nil {
		return nil, nil, err
	}
	return a, rc, nil
}

// RenameAttachment не правит имя молча, как загрузка: пользователь ввел его
// сам и должен увидеть, что не так. Между SVG и растром переименовать нельзя
// — тип ответа зависит от того, SVG ли это.
func (s *WikiService) RenameAttachment(ctx context.Context, ownerID string, wikiID wiki.WikiID, id wiki.AttachmentID, name string) (*wiki.Attachment, error) {
	name = wiki.NormalizeTitle(name)
	if err := wiki.ValidateAttachmentName(name); err != nil {
		return nil, err
	}

	a, err := s.repo.GetAttachment(ctx, ownerID, wikiID, id)
	if err != nil {
		return nil, err
	}
	if !wiki.SameImageKind(a.Name, name) {
		return nil, validation.New("name", "SVG нельзя переименовать в растровую картинку и наоборот")
	}
	if name == a.Name {
		return a, nil
	}

	a.Name = name
	a.UpdatedAt = time.Now().UTC()
	if err := s.repo.RenameAttachment(ctx, a); err != nil {
		return nil, err
	}
	logWikiAttachment("renamed", ownerID, a)
	return a, nil
}

// DeleteAttachment удаляет вложение, даже если на него есть ссылки:
// предупредить о них — забота клиента (AttachmentUsage). Отсутствующее —
// не ошибка, как и у страниц.
func (s *WikiService) DeleteAttachment(ctx context.Context, ownerID string, wikiID wiki.WikiID, id wiki.AttachmentID) error {
	a, err := s.repo.GetAttachment(ctx, ownerID, wikiID, id)
	if errors.Is(err, wiki.ErrAttachmentNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := s.repo.DeleteAttachment(ctx, ownerID, wikiID, id); err != nil && !errors.Is(err, wiki.ErrAttachmentNotFound) {
		return err
	}
	s.deleteObjects(ctx, a.StorageKey)
	logWikiAttachment("deleted", ownerID, a)
	return nil
}

// AttachmentUsage перебирает тексты всех страниц вики. Индекса ссылок нет:
// вопрос задается только перед переименованием и удалением, а личная вики —
// это сотни страниц, а не миллионы.
func (s *WikiService) AttachmentUsage(ctx context.Context, ownerID string, wikiID wiki.WikiID, id wiki.AttachmentID) ([]wiki.PageRef, error) {
	a, err := s.repo.GetAttachment(ctx, ownerID, wikiID, id)
	if err != nil {
		return nil, err
	}
	nodes, err := s.repo.Tree(ctx, ownerID, wikiID)
	if err != nil {
		return nil, err
	}
	titles := make(map[wiki.PageID]string, len(nodes))
	for _, n := range nodes {
		titles[n.ID] = n.Title
	}

	refs := []wiki.PageRef{}
	err = s.repo.EachContent(ctx, ownerID, wikiID, func(pageID wiki.PageID, content string) error {
		if wiki.ReferencesFile(content, a.Name) {
			refs = append(refs, wiki.PageRef{ID: pageID, Title: titles[pageID]})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(refs, func(i, j int) bool { return strings.ToLower(refs[i].Title) < strings.ToLower(refs[j].Title) })
	return refs, nil
}

func (s *WikiService) AttachmentsQuota(ctx context.Context, ownerID string) (*wiki.Quota, error) {
	used, err := s.repo.AttachmentsSize(ctx, ownerID)
	if err != nil {
		return nil, err
	}
	return &wiki.Quota{Used: used, Limit: s.quota}, nil
}

// checkQuota — поместятся ли еще extra байт. Две загрузки одновременно могут
// вдвоем чуть превысить предел: квота — защита от случайного «залить
// гигабайт», а не учет до байта, и блокировка ради нее не нужна.
func (s *WikiService) checkQuota(ctx context.Context, ownerID string, extra int64) error {
	used, err := s.repo.AttachmentsSize(ctx, ownerID)
	if err != nil {
		return err
	}
	if used+extra > s.quota {
		return wiki.ErrQuotaExceeded
	}
	return nil
}

// deleteObjects удаляет байты, на которые база уже не ссылается. Сбой — не
// ошибка запроса: запись удалена, а осиротевший объект виден в логе.
func (s *WikiService) deleteObjects(ctx context.Context, keys ...string) {
	for _, key := range keys {
		if err := s.storage.Delete(context.WithoutCancel(ctx), key); err != nil {
			log.Printf("wiki attachment: orphaned storage object: %v", err)
		}
	}
}

// logWikiAttachment — модифицирующие операции. Имя файла в лог не идет.
func logWikiAttachment(action, ownerID string, a *wiki.Attachment) {
	log.Printf("wiki attachment %s owner_id=%s wiki_id=%s attachment_id=%s", action, ownerID, a.WikiID, a.ID)
}
