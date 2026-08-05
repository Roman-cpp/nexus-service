package fileshare

import (
	"io"
	"strings"
	"time"

	"nexus/internal/domain/catalog"
	"nexus/pkg/validation"
)

const MaxFileSize = 100 << 20 // 100 MB

// MaxFileNameLen предел имени файла в большинстве ФС (в символах, не в байтах)
const MaxFileNameLen = 255

type UploadDTO struct {
	FileName     string
	ContentType  string
	Size         int64
	Reader       io.Reader
	CatalogID    *catalog.CatalogID
	ExpiresAt    *time.Time
	MaxDownloads *int
}

func (d *UploadDTO) Validate() error {
	if d.FileName == "" {
		return ErrInvalidFileName
	}
	// пустой файл — не то же самое, что слишком большой: нулевой размер
	// приходит, когда браузер не смог прочитать выбранный файл (например,
	// он лежит в облаке), и отвечать на это «файл слишком большой» — вранье
	if d.Size <= 0 {
		return ErrEmptyFile
	}
	if d.Size > MaxFileSize {
		return ErrFileTooLarge
	}
	return nil
}

// UpdateDTO частичное изменение метаданных файла: переименование и перенос
// в другой каталог. Содержимое файла не трогается — на диске оно лежит под
// идентификатором записи, а FileName нужен только для отдачи клиенту.
type UpdateDTO struct {
	// FileName nil — имя не меняется
	FileName *string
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
	if d.FileName == nil && !d.Move {
		return ErrEmptyUpdate
	}
	if d.FileName == nil {
		return nil
	}

	name := *d.FileName
	if name == "" || validation.Length(name) > MaxFileNameLen {
		return ErrInvalidFileName
	}
	// разделители пути увели бы файл из своей директории при отдаче
	// и ломают имя в заголовке Content-Disposition
	if strings.ContainsAny(name, `/\`) || name == "." || name == ".." {
		return ErrInvalidFileName
	}
	return nil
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
