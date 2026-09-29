package service

import (
	"context"
	"log"
	"strings"
	"time"

	"nexus/internal/domain/catalog"
	"nexus/internal/domain/fileshare"
)

type CatalogService struct {
	repo    catalog.Repository
	storage fileshare.Storage
}

func NewCatalogService(repo catalog.Repository, storage fileshare.Storage) *CatalogService {
	return &CatalogService{repo: repo, storage: storage}
}

func (s *CatalogService) Create(ctx context.Context, ownerID string, dto *catalog.CreateDTO) (*catalog.Catalog, error) {
	dto.Normalize()
	if err := dto.Validate(); err != nil {
		return nil, err
	}

	if dto.ParentID != nil {
		if _, err := s.repo.GetByID(ctx, ownerID, *dto.ParentID); err != nil {
			return nil, err
		}
	}

	if err := s.ensureNameFree(ctx, ownerID, dto.ParentID, dto.Name, ""); err != nil {
		return nil, err
	}

	c := catalog.NewCatalog(ownerID, dto.Name, dto.ParentID)
	if err := s.repo.Create(ctx, c); err != nil {
		return nil, err
	}
	return c, nil
}

func (s *CatalogService) GetByID(ctx context.Context, ownerID string, id catalog.CatalogID) (*catalog.Catalog, error) {
	return s.repo.GetByID(ctx, ownerID, id)
}

func (s *CatalogService) ListByParent(ctx context.Context, ownerID string, parentID *catalog.CatalogID) ([]*catalog.Catalog, error) {
	return s.repo.ListByParent(ctx, ownerID, parentID)
}

// Update переименовывает каталог и/или переносит его к другому родителю.
// Поддерево не перекладывается: подкаталоги и файлы держат ссылку на
// родителя по идентификатору, поэтому едут следом за одной изменённой строкой.
func (s *CatalogService) Update(ctx context.Context, ownerID string, id catalog.CatalogID, dto *catalog.UpdateDTO) (*catalog.Catalog, error) {
	dto.Normalize()
	if err := dto.Validate(); err != nil {
		return nil, err
	}

	c, err := s.repo.GetByID(ctx, ownerID, id)
	if err != nil {
		return nil, err
	}

	name := c.Name
	if dto.Name != nil {
		name = *dto.Name
	}

	parentID := c.ParentID
	if dto.Move {
		if err := s.ensureMovable(ctx, ownerID, c, dto.ParentID); err != nil {
			return nil, err
		}
		parentID = dto.ParentID
	}

	// имя сверяется с соседями по новому родителю: при переносе каталог
	// конфликтует уже с содержимым получателя, а не своего прежнего уровня
	if err := s.ensureNameFree(ctx, ownerID, parentID, name, id); err != nil {
		return nil, err
	}

	c.Name = name
	c.ParentID = parentID
	c.UpdatedAt = time.Now()
	if err := s.repo.Update(ctx, c); err != nil {
		return nil, err
	}
	return c, nil
}

// Delete удаляет каталог вместе со всем содержимым: подкаталогами и
// файлами на любой глубине.
//
// Сначала база, потом хранилище: если S3 откажет посреди удаления,
// останутся объекты без записей — мусор, но невидимый. Обратный порядок
// оставил бы записи на уже стёртые объекты, и файлы в интерфейсе
// выглядели бы живыми, но не скачивались. Поэтому сбой хранилища здесь
// не ошибка запроса: каталог для пользователя уже удалён.
func (s *CatalogService) Delete(ctx context.Context, ownerID string, id catalog.CatalogID) error {
	paths, err := s.repo.DeleteTree(ctx, ownerID, id)
	if err != nil {
		return err
	}

	// Запрос пользователя уже выполнен — его отмена не должна оставлять
	// объекты в хранилище.
	ctx = context.WithoutCancel(ctx)
	for _, path := range paths {
		if err := s.storage.Delete(ctx, path); err != nil {
			log.Printf("catalog %s: orphaned storage object: %v", id, err)
		}
	}
	return nil
}

// maxCatalogDepth ограничивает подъём по цепочке родителей. Цикл в дереве
// не должен возникать — его и не пускает ensureMovable, — но испорченные
// данные иначе увели бы обход в бесконечный цикл, держа соединение с БД.
const maxCatalogDepth = 64

// ensureMovable проверяет, что каталог можно положить в target: получатель
// существует, принадлежит тому же владельцу и не лежит внутри самого
// переносимого каталога. Последнее — не формальность: каталог, ставший
// потомком собственного поддерева, замкнул бы ветку в кольцо, и она целиком
// исчезла бы из дерева, оставшись в базе.
func (s *CatalogService) ensureMovable(ctx context.Context, ownerID string, c *catalog.Catalog, target *catalog.CatalogID) error {
	// корень — предком чего-либо быть не может, проверять нечего
	if target == nil {
		return nil
	}

	// поднимаемся от получателя к корню: встретили по дороге переносимый
	// каталог — значит, получатель его потомок
	cursor := target
	for depth := 0; cursor != nil; depth++ {
		if depth > maxCatalogDepth {
			return catalog.ErrCyclicParent
		}
		if *cursor == c.ID {
			return catalog.ErrCyclicParent
		}
		parent, err := s.repo.GetByID(ctx, ownerID, *cursor)
		if err != nil {
			return err
		}
		cursor = parent.ParentID
	}
	return nil
}

// ensureNameFree проверяет отсутствие каталога с таким же именем среди siblings.
// excludeID исключает сам каталог из проверки (используется при переименовании).
func (s *CatalogService) ensureNameFree(ctx context.Context, ownerID string, parentID *catalog.CatalogID, name string, excludeID catalog.CatalogID) error {
	siblings, err := s.repo.ListByParent(ctx, ownerID, parentID)
	if err != nil {
		return err
	}
	for _, sib := range siblings {
		if sib.ID == excludeID {
			continue
		}
		if strings.EqualFold(sib.Name, name) {
			return catalog.ErrNameTaken
		}
	}
	return nil
}
