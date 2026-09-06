package handler

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"nexus/internal/domain/catalog"
	"nexus/internal/domain/fileshare"
	ownermw "nexus/internal/middleware"
	"nexus/pkg/httputil"
	"nexus/pkg/pagination"
)

type FileShareHandler struct {
	svc fileshare.Service
}

func NewFileShareHandler(svc fileshare.Service) *FileShareHandler {
	return &FileShareHandler{svc: svc}
}

func (h *FileShareHandler) Upload(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(fileshare.MaxFileSize); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, httputil.CodeValidationError, err.Error())
		return
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, httputil.CodeValidationError, err.Error())
		return
	}
	defer file.Close()

	dto := &fileshare.UploadDTO{
		FileName:    header.Filename,
		ContentType: header.Header.Get("Content-Type"),
		Size:        header.Size,
		Reader:      file,
	}

	if v := r.FormValue("catalog_id"); v != "" {
		id := catalog.CatalogID(v)
		dto.CatalogID = &id
	}

	if v := r.FormValue("expires_at"); v != "" {
		t, err := time.Parse(time.RFC3339, v)
		if err != nil {
			httputil.WriteError(w, http.StatusBadRequest, httputil.CodeValidationError, "invalid expires_at: use RFC3339 format")
			return
		}
		dto.ExpiresAt = &t
	}

	if v := r.FormValue("max_downloads"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n <= 0 {
			httputil.WriteError(w, http.StatusBadRequest, httputil.CodeValidationError, "invalid max_downloads")
			return
		}
		dto.MaxDownloads = &n
	}

	ownerID, _ := ownermw.OwnerID(r.Context())
	f, err := h.svc.Upload(r.Context(), ownerID, dto)
	if err != nil {
		fileshareError(w, err)
		return
	}

	httputil.WriteData(w, http.StatusCreated, f)
}

func (h *FileShareHandler) Download(w http.ResponseWriter, r *http.Request) {
	token := fileshare.Token(chi.URLParam(r, "token"))

	result, err := h.svc.Download(r.Context(), token)
	if err != nil {
		fileshareError(w, err)
		return
	}
	defer result.Reader.Close()

	w.Header().Set("Content-Type", result.ContentType)
	w.Header().Set("Content-Disposition", "attachment; "+encodeFilename(result.FileName))
	w.Header().Set("Content-Length", strconv.FormatInt(result.Size, 10))
	w.WriteHeader(http.StatusOK)
	io.Copy(w, result.Reader) //nolint:errcheck
}

// DownloadAll отдаёт ZIP со всеми файлами владельца. Архив собирается
// потоково прямо в ответ, поэтому — в отличие от Download — здесь нет
// Content-Length: итоговый размер заранее неизвестен.
func (h *FileShareHandler) DownloadAll(w http.ResponseWriter, r *http.Request) {
	ownerID, _ := ownermw.OwnerID(r.Context())

	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", "attachment; "+encodeFilename(archiveFileName()))

	tw := &trackingWriter{w: w}
	// Ошибка, случившаяся после того как в ответ уже ушёл хоть один байт
	// (например, обрыв соединения на середине архива), клиенту всё равно
	// не отдать — там уже не JSON-заголовок, а середина ZIP-потока.
	if err := h.svc.DownloadAll(r.Context(), ownerID, tw); err != nil && !tw.written {
		fileshareError(w, err)
	}
}

func archiveFileName() string {
	return fmt.Sprintf("files-%s.zip", time.Now().Format("2006-01-02"))
}

type trackingWriter struct {
	w       io.Writer
	written bool
}

func (t *trackingWriter) Write(p []byte) (int, error) {
	n, err := t.w.Write(p)
	if n > 0 {
		t.written = true
	}
	return n, err
}

// Preview отдаёт содержимое для показа в браузере: inline-диспозиция,
// поддержка Range и иммутабельный кеш. В отличие от Download не считается
// скачиванием — счётчик не растёт и квота не сгорает.
func (h *FileShareHandler) Preview(w http.ResponseWriter, r *http.Request) {
	token := fileshare.Token(chi.URLParam(r, "token"))

	result, err := h.svc.Preview(r.Context(), token)
	if err != nil {
		fileshareError(w, err)
		return
	}
	defer result.Content.Close()

	w.Header().Set("Content-Type", result.ContentType)
	// nosniff обязателен: без него браузер может «угадать» text/html
	// в файле, объявленном как text/plain, и исполнить его.
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Disposition", "inline; "+encodeFilename(result.FileName))
	// no-cache, а не immutable: содержимое стало изменяемым (см. UpdateContent),
	// а immutable запрещает браузеру переспрашивать вообще — отредактированный
	// файл остался бы старым в кеше на год, и никакой ETag этого бы не спас.
	// no-cache не запрещает хранить ответ, а лишь требует ревалидации: при
	// неизменном содержимом это дешёвый 304 на ETag ниже.
	w.Header().Set("Cache-Control", "private, no-cache")
	w.Header().Set("ETag", strconv.Quote(result.ETag))

	// Range, 206, If-Range, If-None-Match и Content-Length — на нём.
	// Content-Length руками не ставим: для 206 он другой.
	http.ServeContent(w, r, result.FileName, result.ModTime, result.Content)
}

// encodeFilename собирает параметры имени файла для Content-Disposition по
// RFC 6266: ASCII-вариант для старых клиентов и filename* для всего
// остального. Кавычки и переводы строк из ASCII-варианта вырезаем — иначе
// имя файла разрывало бы заголовок.
func encodeFilename(name string) string {
	ascii := strings.NewReplacer(`"`, "", `\`, "", "\n", "", "\r", "").Replace(name)
	// QueryEscape, а не PathEscape: последний оставляет как есть `;`, `,` и
	// `=`, то есть имя вида `a;b.pdf` обрубило бы параметр. Пробел
	// QueryEscape кодирует как `+`, что в ext-value читается буквально.
	escaped := strings.ReplaceAll(url.QueryEscape(name), "+", "%20")

	return fmt.Sprintf("filename=%q; filename*=UTF-8''%s", ascii, escaped)
}

func (h *FileShareHandler) GetByID(w http.ResponseWriter, r *http.Request) {
	id := fileshare.FileShareID(chi.URLParam(r, "id"))
	ownerID, _ := ownermw.OwnerID(r.Context())

	f, err := h.svc.GetByID(r.Context(), ownerID, id)
	if err != nil {
		fileshareError(w, err)
		return
	}

	httputil.WriteData(w, http.StatusOK, f)
}

func (h *FileShareHandler) List(w http.ResponseWriter, r *http.Request) {
	params := pagination.Params{
		Page:  intQuery(r, "page", 1),
		Limit: intQuery(r, "limit", 20),
	}

	var filter fileshare.Filter
	if v := r.URL.Query().Get("catalog_id"); v != "" {
		id := catalog.CatalogID(v)
		filter.CatalogID = &id
	}

	ownerID, _ := ownermw.OwnerID(r.Context())
	result, err := h.svc.List(r.Context(), ownerID, filter, params)
	if err != nil {
		fileshareError(w, err)
		return
	}

	httputil.WritePagination(w, http.StatusOK, result.Items, &httputil.Pagination{
		Total:      result.Total,
		Page:       result.Page,
		Limit:      result.Limit,
		TotalPages: result.TotalPages,
	}, nil)
}

// fileSharePatchBody тело PATCH: переименование и перенос.
// CatalogID — сырой JSON, потому что здесь важны три разных случая:
// поля нет (каталог не меняется), null (в корень) и строка (в этот каталог).
// Обычный *string слил бы первые два в nil.
type fileSharePatchBody struct {
	FileName  *string         `json:"file_name"`
	CatalogID json.RawMessage `json:"catalog_id"`
}

func (h *FileShareHandler) Update(w http.ResponseWriter, r *http.Request) {
	id := fileshare.FileShareID(chi.URLParam(r, "id"))

	var body fileSharePatchBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, httputil.CodeValidationError, err.Error())
		return
	}

	dto := fileshare.UpdateDTO{FileName: body.FileName}

	if len(body.CatalogID) > 0 {
		dto.Move = true
		if string(body.CatalogID) != "null" {
			var raw string
			if err := json.Unmarshal(body.CatalogID, &raw); err != nil || raw == "" {
				httputil.WriteError(w, http.StatusBadRequest, httputil.CodeValidationError,
					"invalid catalog_id: expected id string or null")
				return
			}
			catalogID := catalog.CatalogID(raw)
			dto.CatalogID = &catalogID
		}
	}

	ownerID, _ := ownermw.OwnerID(r.Context())
	f, err := h.svc.Update(r.Context(), ownerID, id, dto)
	if err != nil {
		fileshareError(w, err)
		return
	}

	httputil.WriteData(w, http.StatusOK, f)
}

// UpdateContent заменяет содержимое файла. Тело запроса — сами байты, без
// multipart: заменяется ровно один файл, оборачивать его в форму незачем.
// Content-Type запроса становится типом файла.
func (h *FileShareHandler) UpdateContent(w http.ResponseWriter, r *http.Request) {
	id := fileshare.FileShareID(chi.URLParam(r, "id"))
	defer r.Body.Close()

	// ContentLength -1 при chunked-теле: длина неизвестна заранее, отвергнуть
	// заведомо большое тело не читая не выйдет — на этот случай ниже стоит
	// MaxBytesReader, он оборвёт чтение на пределе.
	if r.ContentLength > fileshare.MaxFileSize {
		fileshareError(w, fileshare.ErrFileTooLarge)
		return
	}

	dto := &fileshare.UpdateContentDTO{
		ContentType: r.Header.Get("Content-Type"),
		Size:        r.ContentLength,
		Reader:      http.MaxBytesReader(w, r.Body, fileshare.MaxFileSize),
	}

	ownerID, _ := ownermw.OwnerID(r.Context())
	f, err := h.svc.UpdateContent(r.Context(), ownerID, id, dto)
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			fileshareError(w, fileshare.ErrFileTooLarge)
			return
		}
		fileshareError(w, err)
		return
	}

	httputil.WriteData(w, http.StatusOK, f)
}

func (h *FileShareHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id := fileshare.FileShareID(chi.URLParam(r, "id"))
	ownerID, _ := ownermw.OwnerID(r.Context())

	if err := h.svc.Delete(r.Context(), ownerID, id); err != nil {
		fileshareError(w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func fileshareError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, fileshare.ErrNotFound):
		httputil.WriteError(w, http.StatusNotFound, httputil.CodeNotFound, err.Error())
	// каталог-получатель не найден или чужой: снаружи это тот же «нет такого»
	case errors.Is(err, catalog.ErrNotFound):
		httputil.WriteError(w, http.StatusNotFound, httputil.CodeNotFound, err.Error())
	case errors.Is(err, fileshare.ErrEmptyUpdate):
		httputil.WriteError(w, http.StatusBadRequest, httputil.CodeValidationError, err.Error())
	case errors.Is(err, fileshare.ErrExpired):
		httputil.WriteError(w, http.StatusGone, httputil.CodeGone, err.Error())
	case errors.Is(err, fileshare.ErrDownloadLimitReached):
		httputil.WriteError(w, http.StatusForbidden, httputil.CodeForbidden, err.Error())
	case errors.Is(err, fileshare.ErrFileTooLarge):
		httputil.WriteError(w, http.StatusRequestEntityTooLarge, httputil.CodePayloadTooLarge, err.Error())
	case errors.Is(err, fileshare.ErrEmptyFile):
		httputil.WriteError(w, http.StatusBadRequest, httputil.CodeValidationError, err.Error())
	case errors.Is(err, fileshare.ErrInvalidFileName):
		httputil.WriteError(w, http.StatusBadRequest, httputil.CodeValidationError, err.Error())
	case errors.Is(err, fileshare.ErrPreviewUnsupported):
		httputil.WriteError(w, http.StatusUnsupportedMediaType, httputil.CodeUnsupportedMediaType, err.Error())
	default:
		httputil.WriteError(w, http.StatusInternalServerError, httputil.CodeInternalError, err.Error())
	}
}
