package service

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"
	"time"

	"nexus/internal/domain/wiki"
	"nexus/pkg/validation"
)

// obsidianAppJSON — настройки хранилища в архиве. Без них Obsidian создает
// новые ссылки в своем формате по умолчанию и кладет картинки в корень, и
// хранилище начинает расходиться с тем, как пишет вики.
const obsidianAppJSON = `{
  "newLinkFormat": "shortest",
  "useMarkdownLinks": false,
  "alwaysUpdateLinks": true,
  "attachmentFolderPath": "_attachments"
}
`

type WikiService struct {
	repo    wiki.Repository
	storage wiki.AttachmentStorage
	// quota — сколько байт вложений можно владельцу во всех его вики.
	quota int64
}

func NewWikiService(repo wiki.Repository, storage wiki.AttachmentStorage, quota int64) *WikiService {
	return &WikiService{repo: repo, storage: storage, quota: quota}
}

// ── Вики ────────────────────────────────────────────────────────────────────

func (s *WikiService) ListWikis(ctx context.Context, ownerID string) ([]*wiki.Wiki, error) {
	return s.repo.ListWikis(ctx, ownerID)
}

func (s *WikiService) GetWiki(ctx context.Context, ownerID string, id wiki.WikiID) (*wiki.Wiki, error) {
	return s.repo.GetWiki(ctx, ownerID, id)
}

func (s *WikiService) CreateWiki(ctx context.Context, ownerID string, dto wiki.WikiDTO) (*wiki.Wiki, error) {
	name := wiki.NormalizeTitle(dto.Name)
	description := strings.TrimSpace(validation.StripControl(dto.Description))
	if err := joinValidation(wiki.ValidateWikiName(name), wiki.ValidateDescription(description)); err != nil {
		return nil, err
	}

	w := wiki.NewWiki(ownerID, name, description)
	if err := s.repo.CreateWiki(ctx, w); err != nil {
		return nil, err
	}
	return w, nil
}

func (s *WikiService) UpdateWiki(ctx context.Context, ownerID string, id wiki.WikiID, dto wiki.WikiUpdateDTO) (*wiki.Wiki, error) {
	if dto.Name == nil && dto.Description == nil {
		return nil, validation.New("body", "Нужно передать хотя бы одно поле: name, description")
	}

	w, err := s.repo.GetWiki(ctx, ownerID, id)
	if err != nil {
		return nil, err
	}

	var errs []error
	if dto.Name != nil {
		w.Name = wiki.NormalizeTitle(*dto.Name)
		errs = append(errs, wiki.ValidateWikiName(w.Name))
	}
	if dto.Description != nil {
		w.Description = strings.TrimSpace(validation.StripControl(*dto.Description))
		errs = append(errs, wiki.ValidateDescription(w.Description))
	}
	if err := joinValidation(errs...); err != nil {
		return nil, err
	}

	w.UpdatedAt = time.Now().UTC()
	if err := s.repo.UpdateWiki(ctx, w); err != nil {
		return nil, err
	}
	return w, nil
}

// DeleteWiki удаляет вики со всеми страницами и вложениями. Подтверждение —
// забота клиента: отдельный эндпоинт на вики целиком случайно не вызвать.
// Отсутствующая вики — не ошибка, как и у страниц.
//
// Строки вложений уходят каскадом, а байты в S3 — отдельно, после того как
// база на них уже не ссылается: ключи для этого читаются до удаления.
func (s *WikiService) DeleteWiki(ctx context.Context, ownerID string, id wiki.WikiID) error {
	attachments, err := s.repo.ListAttachments(ctx, ownerID, id)
	if err != nil {
		return err
	}
	err = s.repo.DeleteWiki(ctx, ownerID, id)
	if errors.Is(err, wiki.ErrWikiNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, a := range attachments {
		s.deleteObjects(ctx, a.StorageKey)
	}
	return nil
}

// ── Страницы ────────────────────────────────────────────────────────────────

func (s *WikiService) Tree(ctx context.Context, ownerID string, wikiID wiki.WikiID) ([]wiki.Node, error) {
	if _, err := s.repo.GetWiki(ctx, ownerID, wikiID); err != nil {
		return nil, err
	}
	return s.repo.Tree(ctx, ownerID, wikiID)
}

// GetByID отдает страницу, только если она из этой вики: адрес страницы
// включает вики, и страница из чужой вики по нему — то же, что никакой.
func (s *WikiService) GetByID(ctx context.Context, ownerID string, wikiID wiki.WikiID, id wiki.PageID) (*wiki.Page, error) {
	p, err := s.repo.GetByID(ctx, ownerID, id)
	if err != nil {
		return nil, err
	}
	if p.WikiID != wikiID {
		return nil, wiki.ErrNotFound
	}
	return p, nil
}

// Create кладет страницу последней среди соседей: новая страница в дереве
// появляется там, где ее ждут, — внизу списка.
func (s *WikiService) Create(ctx context.Context, ownerID string, wikiID wiki.WikiID, dto wiki.CreateDTO) (*wiki.Page, error) {
	title := wiki.NormalizeTitle(dto.Title)
	content := validation.StripControl(dto.Content)
	if err := joinValidation(wiki.ValidateTitle(title), wiki.ValidateContent(content)); err != nil {
		return nil, err
	}

	nodes, err := s.Tree(ctx, ownerID, wikiID)
	if err != nil {
		return nil, err
	}
	if dto.ParentID != nil && !hasNode(nodes, *dto.ParentID) {
		return nil, wiki.ErrNotFound
	}

	position := 0
	for _, n := range wiki.Children(nodes)[parentOf(dto.ParentID)] {
		position = max(position, n.Position+1)
	}

	p := wiki.New(ownerID, wikiID, dto.ParentID, title, content, position)
	if err := s.repo.Create(ctx, p); err != nil {
		return nil, err
	}
	return p, nil
}

// Update меняет название и/или текст. Без изменений версия не растет:
// открыть страницу на правку и сохранить, ничего не тронув, — не правка.
func (s *WikiService) Update(ctx context.Context, ownerID string, wikiID wiki.WikiID, id wiki.PageID, dto wiki.UpdateDTO) (*wiki.Page, error) {
	if dto.Version < 1 {
		return nil, validation.New("version", "Нужна версия страницы, которую правили")
	}
	if dto.Title == nil && dto.Content == nil {
		return nil, validation.New("body", "Нужно передать хотя бы одно поле: title, content")
	}

	p, err := s.GetByID(ctx, ownerID, wikiID, id)
	if err != nil {
		return nil, err
	}
	if p.Version != dto.Version {
		return nil, wiki.ErrVersionConflict
	}

	title, content := p.Title, p.Content
	var errs []error
	if dto.Title != nil {
		title = wiki.NormalizeTitle(*dto.Title)
		errs = append(errs, wiki.ValidateTitle(title))
	}
	if dto.Content != nil {
		content = validation.StripControl(*dto.Content)
		errs = append(errs, wiki.ValidateContent(content))
	}
	if err := joinValidation(errs...); err != nil {
		return nil, err
	}

	if title == p.Title && content == p.Content {
		return p, nil
	}

	p.Title, p.Content = title, content
	p.Version++
	p.UpdatedAt = time.Now().UTC()
	if err := s.repo.Update(ctx, p, dto.Version); err != nil {
		return nil, err
	}
	return p, nil
}

// Move переносит страницу к другому родителю внутри той же вики и/или на
// другое место среди соседей. Версия не растет: текст и название не
// менялись, а открытая на правку страница не должна получить 409 из-за
// перетаскивания в дереве.
func (s *WikiService) Move(ctx context.Context, ownerID string, wikiID wiki.WikiID, id wiki.PageID, dto wiki.MoveDTO) (*wiki.Page, error) {
	if dto.Position < 0 {
		return nil, validation.New("position", "Позиция не может быть отрицательной")
	}

	// дерево — только этой вики: родитель из другой вики в нем не найдется
	nodes, err := s.Tree(ctx, ownerID, wikiID)
	if err != nil {
		return nil, err
	}
	if !hasNode(nodes, id) {
		return nil, wiki.ErrNotFound
	}
	if dto.ParentID != nil && !hasNode(nodes, *dto.ParentID) {
		return nil, wiki.ErrNotFound
	}
	if wiki.IsInside(nodes, dto.ParentID, id) {
		return nil, wiki.ErrCyclicParent
	}

	siblings := wiki.Children(nodes)[parentOf(dto.ParentID)]
	order := wiki.Reorder(siblings, id, dto.Position)
	if err := s.repo.Move(ctx, ownerID, id, dto.ParentID, order); err != nil {
		return nil, err
	}
	return s.repo.GetByID(ctx, ownerID, id)
}

// Delete удаляет страницу. С вложенными — только при recursive: ветку
// целиком одним неосторожным кликом не стереть. Отсутствующая страница —
// не ошибка, как и у заметок: повтор удаления не должен показывать ошибку.
func (s *WikiService) Delete(ctx context.Context, ownerID string, wikiID wiki.WikiID, id wiki.PageID, recursive bool) error {
	nodes, err := s.Tree(ctx, ownerID, wikiID)
	if errors.Is(err, wiki.ErrWikiNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	// страница из другой вики по этому адресу — то же, что отсутствующая
	if !hasNode(nodes, id) {
		return nil
	}
	if !recursive && len(wiki.Children(nodes)[id]) > 0 {
		return wiki.ErrHasChildren
	}

	err = s.repo.Delete(ctx, ownerID, id)
	if errors.Is(err, wiki.ErrNotFound) {
		return nil
	}
	return err
}

// ── Архивы ──────────────────────────────────────────────────────────────────

// WriteArchive пишет одну вики хранилищем Obsidian: страницы — в корне
// архива, рядом .obsidian с настройками.
func (s *WikiService) WriteArchive(ctx context.Context, ownerID string, wikiID wiki.WikiID, w io.Writer) error {
	if _, err := s.repo.GetWiki(ctx, ownerID, wikiID); err != nil {
		return err
	}
	zw := zip.NewWriter(w)
	if err := s.writeVault(ctx, zw, ownerID, wikiID, ""); err != nil {
		return err
	}
	return zw.Close()
}

// WriteAllArchive пишет все вики: папка на вики, в каждой — свой .obsidian.
// Отдельно открыть в Obsidian можно любую папку, а не только архив целиком.
// Названия вики уникальны без учета регистра, поэтому папки не совпадут.
func (s *WikiService) WriteAllArchive(ctx context.Context, ownerID string, w io.Writer) error {
	wikis, err := s.repo.ListWikis(ctx, ownerID)
	if err != nil {
		return err
	}
	zw := zip.NewWriter(w)
	for _, wk := range wikis {
		if err := s.writeVault(ctx, zw, ownerID, wk.ID, wk.Name+"/"); err != nil {
			return err
		}
	}
	return zw.Close()
}

// writeVault пишет одну вики под префиксом prefix. Тексты читаются из базы по
// одному и сразу уходят в ZIP — вся вики в памяти не собирается. Текст
// кладется как есть: он уже в синтаксисе Obsidian. Вложения — в
// _attachments/, куда их кладет и сам Obsidian по настройкам из app.json.
func (s *WikiService) writeVault(ctx context.Context, zw *zip.Writer, ownerID string, wikiID wiki.WikiID, prefix string) error {
	nodes, err := s.repo.Tree(ctx, ownerID, wikiID)
	if err != nil {
		return err
	}
	paths := wiki.VaultPaths(nodes)
	modified := make(map[wiki.PageID]time.Time, len(nodes))
	for _, n := range nodes {
		modified[n.ID] = n.UpdatedAt
	}

	settings, err := zw.CreateHeader(&zip.FileHeader{
		Name:     prefix + ".obsidian/app.json",
		Method:   zip.Deflate,
		Modified: time.Now(),
	})
	if err != nil {
		return err
	}
	if _, err := io.WriteString(settings, obsidianAppJSON); err != nil {
		return err
	}

	err = s.repo.EachContent(ctx, ownerID, wikiID, func(id wiki.PageID, content string) error {
		path, ok := paths[id]
		if !ok {
			return nil
		}
		entry, err := zw.CreateHeader(&zip.FileHeader{
			Name:     prefix + path + ".md",
			Method:   zip.Deflate,
			Modified: modified[id],
		})
		if err != nil {
			return err
		}
		_, err = io.WriteString(entry, content)
		return err
	})
	if err != nil {
		return err
	}
	return s.writeAttachments(ctx, zw, ownerID, wikiID, prefix+attachmentsDir+"/")
}

// attachmentsDir — папка вложений в архиве; та же, что attachmentFolderPath
// в obsidianAppJSON.
const attachmentsDir = "_attachments"

// writeAttachments копирует байты вложений из хранилища в архив потоком.
// PNG, JPEG, GIF и WebP уже сжаты — второй раз их не жмем.
func (s *WikiService) writeAttachments(ctx context.Context, zw *zip.Writer, ownerID string, wikiID wiki.WikiID, dir string) error {
	attachments, err := s.repo.ListAttachments(ctx, ownerID, wikiID)
	if err != nil {
		return err
	}
	for _, a := range attachments {
		method := zip.Store
		if a.ContentType == "image/svg+xml" || a.ContentType == "image/bmp" {
			method = zip.Deflate
		}
		entry, err := zw.CreateHeader(&zip.FileHeader{Name: dir + a.Name, Method: method, Modified: a.UpdatedAt})
		if err != nil {
			return err
		}
		rc, err := s.storage.Get(ctx, a.StorageKey)
		if err != nil {
			return err
		}
		_, err = io.Copy(entry, rc)
		rc.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

// ── Импорт ──────────────────────────────────────────────────────────────────

// Пределы импорта. Архив читается в память целиком (zip нужен произвольный
// доступ), поэтому ограничено и сжатое, и распакованное: архив-бомба из
// гигабайтов нулей не должна дойти до чтения.
const (
	MaxImportArchiveBytes = 64 << 20
	maxImportEntries      = 20000
	maxImportPages        = 5000
	maxImportTextBytes    = 100 << 20
	maxImportImageBytes   = 200 << 20
)

// Import раскладывает архив на вики, страницы и вложения и пишет всё одной
// транзакцией. Файлы не Markdown и не картинки, тексты не в UTF-8 и больше
// 1 МБ, картинки больше 10 МБ не попадают в вики — ответ перечисляет их.
//
// Байты картинок уходят в хранилище до транзакции: S3 в нее не входит. Не
// удалась запись в базу — загруженное удаляется.
func (s *WikiService) Import(ctx context.Context, ownerID string, archive io.ReaderAt, size int64, fileName, name string) (*wiki.ImportResult, error) {
	if name = wiki.NormalizeTitle(name); name != "" {
		if err := wiki.ValidateWikiName(name); err != nil {
			return nil, err
		}
	}

	zr, err := zip.NewReader(archive, size)
	if err != nil {
		return nil, validation.New("file", "Это не ZIP-архив или он повреждён")
	}
	if len(zr.File) > maxImportEntries {
		return nil, validation.New("file", fmt.Sprintf("В архиве больше %d файлов", maxImportEntries))
	}

	files, err := readVaultFiles(zr)
	if err != nil {
		return nil, err
	}

	fallback := wiki.ArchiveName(fileName)
	if fallback == "" || fallback == "Без названия" {
		fallback = "Импорт"
	}
	plan := wiki.PlanImport(files, fallback)
	if name != "" && len(plan.Wikis) == 1 {
		plan.Wikis[0].Name = name
	}

	total := plan.CountPages()
	switch {
	case total == 0:
		return nil, validation.New("file", "В архиве нет страниц Markdown (.md)")
	case total > maxImportPages:
		return nil, validation.New("file", fmt.Sprintf("В архиве больше %d страниц", maxImportPages))
	}

	existing, err := s.repo.ListWikis(ctx, ownerID)
	if err != nil {
		return nil, err
	}
	taken := make(map[string]bool, len(existing))
	for _, w := range existing {
		taken[strings.ToLower(w.Name)] = true
	}

	attachmentsCount, attachmentsSize := plan.CountAttachments()
	if attachmentsSize > 0 {
		if err := s.checkQuota(ctx, ownerID, attachmentsSize); err != nil {
			return nil, err
		}
	}

	result := &wiki.ImportResult{
		Pages:       total,
		Attachments: attachmentsCount,
		// пустой список — [], а не null: клиенту не нужно отличать «нет» от «не прислали»
		Skipped:      append([]wiki.Skipped{}, plan.Skipped[:min(len(plan.Skipped), wiki.MaxSkippedShown)]...),
		SkippedCount: len(plan.Skipped),
		Renamed:      plan.Renamed,
	}
	var imported []wiki.ImportedWiki
	for _, iw := range plan.Wikis {
		wkName := wiki.FreeWikiName(iw.Name, taken)
		taken[strings.ToLower(wkName)] = true
		wk := wiki.NewWiki(ownerID, wkName, "")

		var pages []*wiki.Page
		var flatten func(list []*wiki.ImportPage, parent *wiki.PageID)
		flatten = func(list []*wiki.ImportPage, parent *wiki.PageID) {
			for i, ip := range list {
				p := wiki.New(ownerID, wk.ID, parent, ip.Title, ip.Content, i)
				pages = append(pages, p)
				flatten(ip.Children, &p.ID)
			}
		}
		flatten(iw.Pages, nil)

		var attachments []*wiki.Attachment
		for _, ia := range iw.Attachments {
			attachments = append(attachments, wiki.NewAttachment(ownerID, wk.ID, ia.Name, ia.ContentType, int64(len(ia.Data))))
		}

		wk.PagesCount = len(pages)
		imported = append(imported, wiki.ImportedWiki{Wiki: wk, Pages: pages, Attachments: attachments})
		result.Wikis = append(result.Wikis, wk)
	}

	var stored []string
	for i, iw := range plan.Wikis {
		for j, ia := range iw.Attachments {
			key := imported[i].Attachments[j].StorageKey
			if err := s.storage.Put(ctx, key, bytes.NewReader(ia.Data)); err != nil {
				s.deleteObjects(ctx, stored...)
				return nil, err
			}
			stored = append(stored, key)
		}
	}

	if err := s.repo.ImportWikis(ctx, imported); err != nil {
		s.deleteObjects(ctx, stored...)
		return nil, err
	}
	return result, nil
}

// readVaultFiles читает из архива тексты .md и картинки; у остальных
// файлов берется только путь — для устройства архива и списка пропущенного.
// Файл больше предела страницы или картинки читается на байт сверх него:
// этого хватает, чтобы его отбросить, не распаковывая целиком.
func readVaultFiles(zr *zip.Reader) ([]wiki.VaultFile, error) {
	files := make([]wiki.VaultFile, 0, len(zr.File))
	var textBytes, imageBytes, pages int
	for _, f := range zr.File {
		vf := wiki.VaultFile{Path: f.Name}
		if !f.FileInfo().IsDir() && wiki.IsImageName(f.Name) {
			data, err := readZipEntry(f, wiki.MaxAttachmentBytes+1)
			if err != nil {
				return nil, err
			}
			imageBytes += len(data)
			if imageBytes > maxImportImageBytes {
				return nil, validation.New("file", fmt.Sprintf("Картинок в архиве больше %d МБ", maxImportImageBytes>>20))
			}
			vf.Content = data
		}
		if !f.FileInfo().IsDir() && strings.EqualFold(path.Ext(f.Name), ".md") {
			pages++
			if pages > maxImportPages {
				return nil, validation.New("file", fmt.Sprintf("В архиве больше %d страниц", maxImportPages))
			}
			content, err := readZipEntry(f, wiki.MaxContentBytes+1)
			if err != nil {
				return nil, err
			}
			textBytes += len(content)
			if textBytes > maxImportTextBytes {
				return nil, validation.New("file", "Текста в архиве больше 100 МБ")
			}
			vf.Content = content
		}
		files = append(files, vf)
	}
	return files, nil
}

// readZipEntry читает не больше limit байт файла архива.
func readZipEntry(f *zip.File, limit int64) ([]byte, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, validation.New("file", "Архив повреждён: не читается "+f.Name)
	}
	defer rc.Close()
	data, err := io.ReadAll(io.LimitReader(rc, limit))
	if err != nil {
		return nil, validation.New("file", "Архив повреждён: не читается "+f.Name)
	}
	return data, nil
}

func hasNode(nodes []wiki.Node, id wiki.PageID) bool {
	for _, n := range nodes {
		if n.ID == id {
			return true
		}
	}
	return false
}

func parentOf(id *wiki.PageID) wiki.PageID {
	if id == nil {
		return ""
	}
	return *id
}

// joinValidation склеивает ошибки валидации полей в одну: клиент
// подсвечивает все непрошедшие поля сразу, а не по одному за запрос.
func joinValidation(errs ...error) error {
	var all validation.Errors
	for _, err := range errs {
		var fields validation.Errors
		switch {
		case err == nil:
		case errors.As(err, &fields):
			all = append(all, fields...)
		default:
			return err
		}
	}
	if len(all) == 0 {
		return nil
	}
	return all
}
