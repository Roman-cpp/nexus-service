package service

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"

	"nexus/internal/domain/catalog"
	"nexus/internal/domain/event"
	"nexus/internal/domain/fileshare"
	"nexus/pkg/pagination"
)

// eventsCatalogName — каталог в корне «Диска», внутри которого у каждого
// мероприятия своя папка для файлов.
const eventsCatalogName = "Мероприятия"

// maxNameSuffix — сколько вариантов «Название (N)» перебирать, пока не
// найдется свободное имя папки. Больше — уже не совпадение, а ошибка.
const maxNameSuffix = 100

// EventService бизнес-логика мероприятий. Файлы мероприятия — это файлы
// «Диска», поэтому сервис опирается на сервисы файлов и каталогов, а не
// ходит в их таблицы сам: проверки владельца и хранилище остаются там.
type EventService struct {
	repo     event.Repository
	files    fileshare.Service
	catalogs catalog.Service
}

func NewEventService(repo event.Repository, files fileshare.Service, catalogs catalog.Service) *EventService {
	return &EventService{repo: repo, files: files, catalogs: catalogs}
}

func (s *EventService) Create(ctx context.Context, ownerID string, dto event.CreateDTO) (*event.Event, error) {
	dto.Normalize()
	e := event.NewEvent(ownerID, dto)
	if err := e.Validate(); err != nil {
		return nil, err
	}
	schedule, err := e.Schedule()
	if err != nil {
		return nil, err
	}

	if err := s.repo.Create(ctx, e, schedule); err != nil {
		return nil, err
	}

	logEvent("created", ownerID, e.ID)
	return e, nil
}

func (s *EventService) GetByID(ctx context.Context, ownerID string, id event.EventID) (*event.Details, error) {
	e, err := s.repo.GetByID(ctx, ownerID, id)
	if err != nil {
		return nil, err
	}

	files, err := s.repo.ListFiles(ctx, ownerID, id)
	if err != nil {
		return nil, err
	}
	return &event.Details{Event: e, Files: files}, nil
}

func (s *EventService) List(ctx context.Context, ownerID string, filter event.Filter, p pagination.Params) (*pagination.Result[*event.Event], error) {
	return s.repo.List(ctx, ownerID, filter, p)
}

// Update частично меняет мероприятие. Проверяется итоговое состояние, а не
// только пришедшие поля: «конец не раньше начала» касается пары полей.
// Переименование тянет за собой и папку в «Диске» — иначе она так и
// называлась бы по старому имени.
func (s *EventService) Update(ctx context.Context, ownerID string, id event.EventID, dto event.UpdateDTO) (*event.Event, error) {
	if dto.IsEmpty() {
		return nil, event.ErrEmptyUpdate
	}
	dto.Normalize()

	e, err := s.repo.GetByID(ctx, ownerID, id)
	if err != nil {
		return nil, err
	}

	oldTitle := e.Title
	e.Apply(dto)
	if err := e.Validate(); err != nil {
		return nil, err
	}
	// пересчитывается при любой правке: сдвинули дату, время или пояс —
	// напоминания едут следом
	schedule, err := e.Schedule()
	if err != nil {
		return nil, err
	}

	if err := s.repo.Update(ctx, e, schedule); err != nil {
		return nil, err
	}

	if e.Title != oldTitle && e.CatalogID != nil {
		s.renameCatalog(ctx, ownerID, *e.CatalogID, e.Title)
	}

	logEvent("updated", ownerID, e.ID)
	return e, nil
}

// Delete удаляет мероприятие. Каталог с файлами удаляется раньше самого
// мероприятия: при сбое на нем мероприятие остается, и повтор доделает
// работу, а не оставит в «Диске» папку без хозяина.
func (s *EventService) Delete(ctx context.Context, ownerID string, id event.EventID, deleteFiles bool) error {
	e, err := s.repo.GetByID(ctx, ownerID, id)
	if errors.Is(err, event.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}

	if deleteFiles && e.CatalogID != nil {
		if err := s.catalogs.Delete(ctx, ownerID, *e.CatalogID); err != nil && !errors.Is(err, catalog.ErrNotFound) {
			return err
		}
	}

	if err := s.repo.Delete(ctx, ownerID, id); err != nil && !errors.Is(err, event.ErrNotFound) {
		return err
	}

	logEvent("deleted", ownerID, id)
	return nil
}

func (s *EventService) UploadFile(ctx context.Context, ownerID string, id event.EventID, dto *fileshare.UploadDTO) (*fileshare.FileShare, error) {
	e, err := s.repo.GetByID(ctx, ownerID, id)
	if err != nil {
		return nil, err
	}

	catalogID, err := s.ensureCatalog(ctx, e)
	if err != nil {
		return nil, err
	}
	dto.CatalogID = &catalogID

	f, err := s.files.Upload(ctx, ownerID, dto)
	if err != nil {
		return nil, err
	}

	if err := s.repo.AttachFile(ctx, id, f.ID); err != nil {
		// Файл уже в «Диске», в папке мероприятия: пользователь найдет его
		// там и прикрепит повторно. Удалять загруженное из-за сбоя связи
		// хуже — повторная загрузка большого файла дороже.
		return nil, fmt.Errorf("attach uploaded file %s: %w", f.ID, err)
	}

	logEvent("file uploaded", ownerID, id)
	return f, nil
}

func (s *EventService) AttachFile(ctx context.Context, ownerID string, id event.EventID, fileID fileshare.FileShareID) (*fileshare.FileShare, error) {
	if _, err := s.repo.GetByID(ctx, ownerID, id); err != nil {
		return nil, err
	}
	// чужой файл неотличим от несуществующего — GetByID ищет по владельцу
	f, err := s.files.GetByID(ctx, ownerID, fileID)
	if err != nil {
		return nil, err
	}

	if err := s.repo.AttachFile(ctx, id, fileID); err != nil {
		return nil, err
	}

	logEvent("file attached", ownerID, id)
	return f, nil
}

func (s *EventService) DetachFile(ctx context.Context, ownerID string, id event.EventID, fileID fileshare.FileShareID) error {
	// Проверка владельца мероприятия обязательна: DetachFile в репозитории
	// ищет только по паре id, и без нее можно было бы снимать чужие связи.
	if _, err := s.repo.GetByID(ctx, ownerID, id); err != nil {
		if errors.Is(err, event.ErrNotFound) {
			return nil
		}
		return err
	}

	if err := s.repo.DetachFile(ctx, id, fileID); err != nil {
		return err
	}

	logEvent("file detached", ownerID, id)
	return nil
}

// ensureCatalog отдает папку мероприятия в «Диске», заводя ее при первой
// загрузке: «Мероприятия/<название>». Папку могли удалить в «Диске» — тогда
// FK обнулил catalog_id, и заводится новая.
func (s *EventService) ensureCatalog(ctx context.Context, e *event.Event) (catalog.CatalogID, error) {
	if e.CatalogID != nil {
		return *e.CatalogID, nil
	}

	root, err := s.findOrCreateRoot(ctx, e.OwnerID)
	if err != nil {
		return "", err
	}

	c, err := s.createUnique(ctx, e.OwnerID, &root, e.Title)
	if err != nil {
		return "", err
	}

	set, err := s.repo.SetCatalog(ctx, e.OwnerID, e.ID, c.ID)
	if err != nil {
		return "", err
	}
	if set {
		return c.ID, nil
	}

	// Параллельная загрузка успела завести свою папку раньше: берем ее, а
	// свою, еще пустую, убираем.
	if err := s.catalogs.Delete(ctx, e.OwnerID, c.ID); err != nil {
		log.Printf("event %s: orphaned catalog %s: %v", e.ID, c.ID, err)
	}
	fresh, err := s.repo.GetByID(ctx, e.OwnerID, e.ID)
	if err != nil {
		return "", err
	}
	if fresh.CatalogID == nil {
		return "", fmt.Errorf("event %s: catalog vanished during upload", e.ID)
	}
	return *fresh.CatalogID, nil
}

// findOrCreateRoot ищет «Мероприятия» в корне «Диска». Регистр не важен —
// так же сравнивает имена сам сервис каталогов.
func (s *EventService) findOrCreateRoot(ctx context.Context, ownerID string) (catalog.CatalogID, error) {
	roots, err := s.catalogs.ListByParent(ctx, ownerID, nil)
	if err != nil {
		return "", err
	}
	for _, c := range roots {
		if strings.EqualFold(c.Name, eventsCatalogName) {
			return c.ID, nil
		}
	}

	c, err := s.catalogs.Create(ctx, ownerID, &catalog.CreateDTO{Name: eventsCatalogName})
	if err != nil {
		return "", err
	}
	return c.ID, nil
}

// createUnique заводит папку с именем name, а если оно занято — «name (2)»,
// «name (3)» и так далее: два мероприятия с одинаковым названием (ежегодная
// конференция) — обычное дело.
func (s *EventService) createUnique(ctx context.Context, ownerID string, parentID *catalog.CatalogID, name string) (*catalog.Catalog, error) {
	for n := 1; n <= maxNameSuffix; n++ {
		c, err := s.catalogs.Create(ctx, ownerID, &catalog.CreateDTO{Name: numbered(name, n), ParentID: parentID})
		if errors.Is(err, catalog.ErrNameTaken) {
			continue
		}
		return c, err
	}
	return nil, catalog.ErrNameTaken
}

// renameCatalog переименовывает папку вслед за мероприятием. Неудача не
// ломает сохранение: имя папки — удобство, а не данные мероприятия.
func (s *EventService) renameCatalog(ctx context.Context, ownerID string, id catalog.CatalogID, title string) {
	for n := 1; n <= maxNameSuffix; n++ {
		name := numbered(title, n)
		_, err := s.catalogs.Update(ctx, ownerID, id, &catalog.UpdateDTO{Name: &name})
		if errors.Is(err, catalog.ErrNameTaken) {
			continue
		}
		if err != nil && !errors.Is(err, catalog.ErrNotFound) {
			log.Printf("event catalog %s: rename failed: %v", id, err)
		}
		return
	}
}

func numbered(name string, n int) string {
	if n == 1 {
		return name
	}
	return fmt.Sprintf("%s (%d)", name, n)
}

// logEvent пишет модифицирующие операции. Название, место и заметка в лог не
// идут — это пользовательский контент.
func logEvent(action, ownerID string, id event.EventID) {
	log.Printf("event %s owner_id=%s event_id=%s", action, ownerID, id)
}
