package event

import (
	"context"

	"nexus/internal/domain/fileshare"
	"nexus/pkg/pagination"
)

// Service интерфейс бизнес-логики мероприятий
type Service interface {
	Create(ctx context.Context, ownerID string, dto CreateDTO) (*Event, error)
	GetByID(ctx context.Context, ownerID string, id EventID) (*Details, error)
	List(ctx context.Context, ownerID string, filter Filter, p pagination.Params) (*pagination.Result[*Event], error)
	Update(ctx context.Context, ownerID string, id EventID, dto UpdateDTO) (*Event, error)
	// Delete удаляет мероприятие. deleteFiles — заодно удалить его каталог в
	// «Диске» со всем содержимым; файлы, прикрепленные из других каталогов,
	// остаются в любом случае. Идемпотентно.
	Delete(ctx context.Context, ownerID string, id EventID, deleteFiles bool) error

	// UploadFile загружает файл в каталог мероприятия (заводит его при
	// первой загрузке) и прикрепляет.
	UploadFile(ctx context.Context, ownerID string, id EventID, dto *fileshare.UploadDTO) (*fileshare.FileShare, error)
	// AttachFile прикрепляет файл, уже лежащий в «Диске».
	AttachFile(ctx context.Context, ownerID string, id EventID, fileID fileshare.FileShareID) (*fileshare.FileShare, error)
	// DetachFile открепляет файл; в «Диске» он остается. Идемпотентно.
	DetachFile(ctx context.Context, ownerID string, id EventID, fileID fileshare.FileShareID) error
}
