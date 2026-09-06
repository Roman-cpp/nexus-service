package fileshare

import (
	"errors"
	"io"
	"strings"
	"time"

	"nexus/internal/domain/catalog"
	"nexus/pkg/validation"
)

const MaxFileSize = 100 << 20 // 100 MB

type UploadDTO struct {
	FileName     string `field:"file_name" validate:"required"`
	ContentType  string
	Size         int64
	Reader       io.Reader
	CatalogID    *catalog.CatalogID
	ExpiresAt    *time.Time
	MaxDownloads *int
}

func (d *UploadDTO) Validate() error {
	if err := validation.Struct(d); err != nil {
		return nameError(err)
	}
	// Нулевой размер разрешён: файл может быть создан пустым прямо в
	// приложении и наполнен позже через UpdateContent.
	//
	// Раньше здесь стоял отказ — нулевой размер приходит и тогда, когда
	// браузер не смог прочитать выбранный файл (например, он лежит в облаке).
	// Отличить один случай от другого по телу запроса нельзя, поэтому
	// диагностика про облако осталась там, где она и была полезной, — на
	// клиенте, до отправки (validateUploadFile).
	if d.Size < 0 {
		return ErrEmptyFile
	}
	if d.Size > MaxFileSize {
		return ErrFileTooLarge
	}
	return nil
}

// UpdateContentDTO замена содержимого файла на месте. Имя, каталог, токен и
// счётчик скачиваний не трогаются: правка не должна ломать уже выданные
// публичные ссылки.
type UpdateContentDTO struct {
	// ContentType пустой — тип не меняется. Расширение и имя остаются
	// прежними, так что заявленный тип обычно остаётся верным.
	ContentType string
	// Size предварительная длина из Content-Length, нужна только чтобы
	// отвергнуть заведомо большое тело не читая. Отрицательная означает
	// «неизвестна» (chunked). Фактический размер считается при записи.
	Size   int64
	Reader io.Reader
}

func (d *UpdateContentDTO) Validate() error {
	if d.Size > MaxFileSize {
		return ErrFileTooLarge
	}
	return nil
}

// UpdateDTO частичное изменение метаданных файла: переименование и перенос
// в другой каталог. Содержимое файла не трогается — на диске оно лежит под
// идентификатором записи, а FileName нужен только для отдачи клиенту.
type UpdateDTO struct {
	// FileName nil — имя не меняется (omitnil, а не omitempty: пустое имя
	// передали осознанно, и это ошибка; required у указателя проверяет сам
	// указатель, поэтому пустую строку ловит notblank). max — предел имени файла в
	// большинстве ФС, в символах, а не в байтах. filename запрещает
	// разделители пути: они увели бы файл из своей директории при отдаче
	// и ломают имя в заголовке Content-Disposition
	FileName *string `field:"file_name" validate:"omitnil,notblank,max=255,filename"`
	// Move true — файл переезжает в CatalogID; CatalogID при этом nil
	// означает корень хранилища
	Move      bool
	CatalogID *catalog.CatalogID
}

// Normalize приводит имя к виду, в котором оно хранится.
func (d *UpdateDTO) Normalize() {
	if d.FileName != nil {
		name := strings.TrimSpace(validation.StripControl(*d.FileName))
		d.FileName = &name
	}
}

func (d *UpdateDTO) Validate() error {
	// правило про несколько полей сразу тегом не выражается
	if d.FileName == nil && !d.Move {
		return ErrEmptyUpdate
	}
	return nameError(validation.Struct(d))
}

// nameError переводит ошибку валидации в доменную: обработчик файлов
// разбирает sentinel-ошибки, а не details полей. Тегами проверяется только
// имя, поэтому любая ошибка — про него.
func nameError(err error) error {
	var fields validation.Errors
	if !errors.As(err, &fields) {
		return err
	}
	return ErrInvalidFileName
}

type DownloadResult struct {
	FileName    string
	ContentType string
	Size        int64
	Reader      io.ReadCloser
}

// PreviewResult — то же содержимое, но для отдачи через http.ServeContent:
// отсюда ReadSeeker (Range), ModTime (If-Modified-Since) и ETag (If-Range,
// If-None-Match). Size не нужен — ServeContent берёт его через Seek.
type PreviewResult struct {
	FileName string
	// Сведённый к белому списку тип, а не заявленный при загрузке.
	ContentType string
	ModTime     time.Time
	ETag        string
	Content     io.ReadSeekCloser
}
