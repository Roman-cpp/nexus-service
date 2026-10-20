package event

import (
	"context"
	"time"

	"nexus/internal/domain/calendar"
	"nexus/internal/domain/catalog"
	"nexus/internal/domain/fileshare"
	"nexus/pkg/pagination"
)

// Filter выборка мероприятий. From/To — границы по датам включительно,
// nil — без границы. Попадает мероприятие, пересекающее диапазон: оно
// началось не позже To и закончилось не раньше From — так в календаре
// видны и многодневные, начавшиеся в прошлом месяце.
type Filter struct {
	From *calendar.Date
	To   *calendar.Date
	// Desc — от поздних к ранним: «Прошедшие» показываются с последнего.
	Desc bool
}

// Repository интерфейс хранилища мероприятий
type Repository interface {
	// Create и Update пишут мероприятие вместе с напоминаниями (schedule —
	// из Event.Schedule) одной транзакцией.
	Create(ctx context.Context, e *Event, schedule []Reminder) error
	GetByID(ctx context.Context, ownerID string, id EventID) (*Event, error)
	// List отдает мероприятия без заметки (Note пустой): она бывает
	// большой, а списку и календарю не нужна.
	List(ctx context.Context, ownerID string, filter Filter, p pagination.Params) (*pagination.Result[*Event], error)
	Update(ctx context.Context, e *Event, schedule []Reminder) error
	Delete(ctx context.Context, ownerID string, id EventID) error

	// SetCatalog привязывает каталог «Диска», только если у мероприятия его
	// еще нет. false — уже привязан (параллельная загрузка успела раньше).
	SetCatalog(ctx context.Context, ownerID string, id EventID, catalogID catalog.CatalogID) (bool, error)

	// ListFiles — файлы мероприятия, от прикрепленных раньше к позже.
	ListFiles(ctx context.Context, ownerID string, id EventID) ([]*fileshare.FileShare, error)
	// AttachFile идемпотентен: повторное прикрепление того же файла — не ошибка.
	AttachFile(ctx context.Context, id EventID, fileID fileshare.FileShareID) error
	// DetachFile снимает связь; файл в «Диске» остается.
	DetachFile(ctx context.Context, id EventID, fileID fileshare.FileShareID) error

	// ClaimDue забирает до limit напоминаний, чей момент наступил к now, и
	// отмечает их забранными. Повторно они не вернутся.
	ClaimDue(ctx context.Context, now time.Time, limit int) ([]DueReminder, error)
}
