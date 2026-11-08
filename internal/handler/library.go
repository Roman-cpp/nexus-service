package handler

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"nexus/internal/domain/library"
	ownermw "nexus/internal/middleware"
	"nexus/pkg/httputil"
	"nexus/pkg/validation"
)

// libraryFileDeadline — загрузка и отдача PDF до 100 МБ по мобильной сети
// в общие 15 секунд сервера не укладываются.
const libraryFileDeadline = 10 * time.Minute

type LibraryHandler struct {
	svc library.Service
}

func NewLibraryHandler(svc library.Service) *LibraryHandler {
	return &LibraryHandler{svc: svc}
}

// bookBody тело книги. Указатели различают «не передано» и «пусто»; у
// года, оценки и дат null осмыслен — «очистить».
type bookBody struct {
	Title       *string                  `json:"title"`
	Authors     *[]string                `json:"authors"`
	Description *string                  `json:"description"`
	URL         *string                  `json:"url"`
	Status      *string                  `json:"status"`
	Note        *string                  `json:"note"`
	ShelfIDs    *[]library.ShelfID       `json:"shelf_ids"`
	Year        library.Nullable[int]    `json:"year"`
	Rating      library.Nullable[int]    `json:"rating"`
	StartedOn   library.Nullable[string] `json:"started_on"`
	FinishedOn  library.Nullable[string] `json:"finished_on"`
}

type shelfBody struct {
	Name  *string `json:"name"`
	Color *string `json:"color"`
}

func (h *LibraryHandler) List(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	filter, err := library.ParseListFilter(q.Get("status"), q.Get("shelf"), q.Get("q"), q.Get("sort"))
	if err != nil {
		libraryError(w, err)
		return
	}
	ownerID, _ := ownermw.OwnerID(r.Context())
	list, err := h.svc.List(r.Context(), ownerID, filter)
	if err != nil {
		libraryError(w, err)
		return
	}
	httputil.WriteData(w, http.StatusOK, list)
}

func (h *LibraryHandler) Create(w http.ResponseWriter, r *http.Request) {
	today, err := libraryToday(r)
	if err != nil {
		libraryError(w, err)
		return
	}
	var body bookBody
	if err := decodeJSON(w, r, &body); err != nil {
		libraryError(w, err)
		return
	}
	dto := library.CreateBookDTO{
		Title:       deref(body.Title),
		Description: deref(body.Description),
		URL:         deref(body.URL),
		Status:      (*library.Status)(body.Status),
		Note:        deref(body.Note),
		Year:        body.Year.Value,
		Rating:      body.Rating.Value,
		StartedOn:   body.StartedOn.Value,
		FinishedOn:  body.FinishedOn.Value,
	}
	if body.Authors != nil {
		dto.Authors = *body.Authors
	}
	if body.ShelfIDs != nil {
		dto.ShelfIDs = *body.ShelfIDs
	}
	ownerID, _ := ownermw.OwnerID(r.Context())
	b, err := h.svc.Create(r.Context(), ownerID, dto, today)
	if err != nil {
		libraryError(w, err)
		return
	}
	httputil.WriteData(w, http.StatusCreated, b)
}

func (h *LibraryHandler) Get(w http.ResponseWriter, r *http.Request) {
	id, ok := bookIDParam(w, r)
	if !ok {
		return
	}
	ownerID, _ := ownermw.OwnerID(r.Context())
	b, err := h.svc.Get(r.Context(), ownerID, id)
	if err != nil {
		libraryError(w, err)
		return
	}
	httputil.WriteData(w, http.StatusOK, b)
}

func (h *LibraryHandler) Update(w http.ResponseWriter, r *http.Request) {
	id, ok := bookIDParam(w, r)
	if !ok {
		return
	}
	today, err := libraryToday(r)
	if err != nil {
		libraryError(w, err)
		return
	}
	var body bookBody
	if err := decodeJSON(w, r, &body); err != nil {
		libraryError(w, err)
		return
	}
	ownerID, _ := ownermw.OwnerID(r.Context())
	b, err := h.svc.Update(r.Context(), ownerID, id, library.UpdateBookDTO{
		Title:       body.Title,
		Authors:     body.Authors,
		Description: body.Description,
		URL:         body.URL,
		Status:      (*library.Status)(body.Status),
		Note:        body.Note,
		ShelfIDs:    body.ShelfIDs,
		Year:        body.Year,
		Rating:      body.Rating,
		StartedOn:   body.StartedOn,
		FinishedOn:  body.FinishedOn,
	}, today)
	if err != nil {
		libraryError(w, err)
		return
	}
	httputil.WriteData(w, http.StatusOK, b)
}

func (h *LibraryHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id, ok := bookIDParam(w, r)
	if !ok {
		return
	}
	ownerID, _ := ownermw.OwnerID(r.Context())
	if err := h.svc.Delete(r.Context(), ownerID, id); err != nil {
		libraryError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// SaveProgress — страница из читалки: {"page": N}. Клиент шлет его и через
// fetch keepalive при закрытии вкладки — ответ тогда никто не читает.
func (h *LibraryHandler) SaveProgress(w http.ResponseWriter, r *http.Request) {
	id, ok := bookIDParam(w, r)
	if !ok {
		return
	}
	today, err := libraryToday(r)
	if err != nil {
		libraryError(w, err)
		return
	}
	var body struct {
		Page *int `json:"page"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		libraryError(w, err)
		return
	}
	if body.Page == nil {
		libraryError(w, validation.New("page", "Укажите номер страницы"))
		return
	}
	ownerID, _ := ownermw.OwnerID(r.Context())
	b, err := h.svc.SaveProgress(r.Context(), ownerID, id, library.ProgressDTO{Page: *body.Page, Today: today})
	if err != nil {
		libraryError(w, err)
		return
	}
	httputil.WriteData(w, http.StatusOK, b)
}

// ── Файлы ───────────────────────────────────────────────────────────────────

// UploadPDF — multipart: file и необязательный page_count. Файл больше
// 32 МБ multipart кладет во временный файл, а не держит в памяти.
func (h *LibraryHandler) UploadPDF(w http.ResponseWriter, r *http.Request) {
	id, ok := bookIDParam(w, r)
	if !ok {
		return
	}
	extendDeadlines(w)

	// сверх файла — запас на заголовки частей и page_count
	r.Body = http.MaxBytesReader(w, r.Body, library.MaxPDFBytes+1<<20)
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			libraryError(w, library.ErrFileTooLarge)
			return
		}
		libraryError(w, validation.New("file", "Ожидается PDF в поле file (multipart/form-data)"))
		return
	}
	defer r.MultipartForm.RemoveAll()

	file, header, err := r.FormFile("file")
	if err != nil {
		libraryError(w, validation.New("file", "Выберите файл PDF"))
		return
	}
	defer file.Close()

	up := library.Upload{Reader: file, Size: header.Size}
	if raw := r.FormValue("page_count"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil {
			libraryError(w, validation.New("page_count", "Ожидается целое число больше нуля"))
			return
		}
		up.PageCount = &n
	}

	ownerID, _ := ownermw.OwnerID(r.Context())
	b, err := h.svc.UploadPDF(r.Context(), ownerID, id, up)
	if err != nil {
		libraryError(w, err)
		return
	}
	httputil.WriteData(w, http.StatusOK, b)
}

// UploadCover — байты картинки прямо в теле (JPEG или PNG), как фото
// контакта; размер ограничивает сервис при чтении.
func (h *LibraryHandler) UploadCover(w http.ResponseWriter, r *http.Request) {
	id, ok := bookIDParam(w, r)
	if !ok {
		return
	}
	ownerID, _ := ownermw.OwnerID(r.Context())
	b, err := h.svc.UploadCover(r.Context(), ownerID, id, r.Body)
	if err != nil {
		libraryError(w, err)
		return
	}
	httputil.WriteData(w, http.StatusOK, b)
}

// PDF отдает документ с Range: читалка (pdf.js) тянет его кусками, а не
// целиком. ?download=1 — скачать файлом. no-cache, а не immutable: адрес у
// PDF постоянный, а файл можно заменить; ETag — id файла, при неизменном
// содержимом ревалидация — дешевый 304.
func (h *LibraryHandler) PDF(w http.ResponseWriter, r *http.Request) {
	id, ok := bookIDParam(w, r)
	if !ok {
		return
	}
	ownerID, _ := ownermw.OwnerID(r.Context())
	f, b, content, err := h.svc.OpenFile(r.Context(), ownerID, id, library.KindPDF)
	if err != nil {
		libraryError(w, err)
		return
	}
	defer content.Close()
	extendDeadlines(w)

	disposition := "inline"
	if r.URL.Query().Get("download") == "1" {
		disposition = "attachment"
	}
	w.Header().Set("Content-Type", f.ContentType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Disposition", disposition+"; "+encodeFilename(pdfFileName(b.Title)))
	w.Header().Set("Cache-Control", "private, no-cache")
	w.Header().Set("ETag", strconv.Quote(string(f.ID)))
	http.ServeContent(w, r, "", f.CreatedAt, content)
}

// Cover отдает обложку. Клиент добавляет к адресу ?v=<id обложки>, и новая
// обложка — это новый адрес, поэтому кеш долгий и неизменяемый.
func (h *LibraryHandler) Cover(w http.ResponseWriter, r *http.Request) {
	id, ok := bookIDParam(w, r)
	if !ok {
		return
	}
	ownerID, _ := ownermw.OwnerID(r.Context())
	f, _, content, err := h.svc.OpenFile(r.Context(), ownerID, id, library.KindCover)
	if err != nil {
		libraryError(w, err)
		return
	}
	defer content.Close()

	w.Header().Set("Content-Type", f.ContentType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
	w.Header().Set("ETag", strconv.Quote(string(f.ID)))
	http.ServeContent(w, r, "", f.CreatedAt, content)
}

func (h *LibraryHandler) DeletePDF(w http.ResponseWriter, r *http.Request) {
	h.deleteFile(w, r, library.KindPDF)
}

func (h *LibraryHandler) DeleteCover(w http.ResponseWriter, r *http.Request) {
	h.deleteFile(w, r, library.KindCover)
}

func (h *LibraryHandler) deleteFile(w http.ResponseWriter, r *http.Request, kind library.FileKind) {
	id, ok := bookIDParam(w, r)
	if !ok {
		return
	}
	ownerID, _ := ownermw.OwnerID(r.Context())
	b, err := h.svc.DeleteFile(r.Context(), ownerID, id, kind)
	if err != nil {
		libraryError(w, err)
		return
	}
	httputil.WriteData(w, http.StatusOK, b)
}

// Usage — место под файлы библиотеки.
func (h *LibraryHandler) Usage(w http.ResponseWriter, r *http.Request) {
	ownerID, _ := ownermw.OwnerID(r.Context())
	u, err := h.svc.Usage(r.Context(), ownerID)
	if err != nil {
		libraryError(w, err)
		return
	}
	httputil.WriteData(w, http.StatusOK, u)
}

// ── Полки ───────────────────────────────────────────────────────────────────

func (h *LibraryHandler) ListShelves(w http.ResponseWriter, r *http.Request) {
	ownerID, _ := ownermw.OwnerID(r.Context())
	list, err := h.svc.ListShelves(r.Context(), ownerID)
	if err != nil {
		libraryError(w, err)
		return
	}
	httputil.WriteData(w, http.StatusOK, list)
}

func (h *LibraryHandler) CreateShelf(w http.ResponseWriter, r *http.Request) {
	var body shelfBody
	if err := decodeJSON(w, r, &body); err != nil {
		libraryError(w, err)
		return
	}
	ownerID, _ := ownermw.OwnerID(r.Context())
	sh, err := h.svc.CreateShelf(r.Context(), ownerID, library.CreateShelfDTO{
		Name:  deref(body.Name),
		Color: (*library.Color)(body.Color),
	})
	if err != nil {
		libraryError(w, err)
		return
	}
	httputil.WriteData(w, http.StatusCreated, sh)
}

func (h *LibraryHandler) UpdateShelf(w http.ResponseWriter, r *http.Request) {
	id, ok := uuidParam[library.ShelfID](w, r, "shelfId")
	if !ok {
		return
	}
	var body shelfBody
	if err := decodeJSON(w, r, &body); err != nil {
		libraryError(w, err)
		return
	}
	ownerID, _ := ownermw.OwnerID(r.Context())
	sh, err := h.svc.UpdateShelf(r.Context(), ownerID, id, library.UpdateShelfDTO{
		Name:  body.Name,
		Color: (*library.Color)(body.Color),
	})
	if err != nil {
		libraryError(w, err)
		return
	}
	httputil.WriteData(w, http.StatusOK, sh)
}

func (h *LibraryHandler) DeleteShelf(w http.ResponseWriter, r *http.Request) {
	id, ok := uuidParam[library.ShelfID](w, r, "shelfId")
	if !ok {
		return
	}
	ownerID, _ := ownermw.OwnerID(r.Context())
	if err := h.svc.DeleteShelf(r.Context(), ownerID, id); err != nil {
		libraryError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ── Закладки страниц ────────────────────────────────────────────────────────

func (h *LibraryHandler) ListMarks(w http.ResponseWriter, r *http.Request) {
	bookID, ok := bookIDParam(w, r)
	if !ok {
		return
	}
	ownerID, _ := ownermw.OwnerID(r.Context())
	list, err := h.svc.ListMarks(r.Context(), ownerID, bookID)
	if err != nil {
		libraryError(w, err)
		return
	}
	httputil.WriteData(w, http.StatusOK, list)
}

func (h *LibraryHandler) CreateMark(w http.ResponseWriter, r *http.Request) {
	bookID, ok := bookIDParam(w, r)
	if !ok {
		return
	}
	var body struct {
		Page  *int    `json:"page"`
		Label *string `json:"label"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		libraryError(w, err)
		return
	}
	if body.Page == nil {
		libraryError(w, validation.New("page", "Укажите номер страницы"))
		return
	}
	ownerID, _ := ownermw.OwnerID(r.Context())
	m, err := h.svc.CreateMark(r.Context(), ownerID, bookID, library.CreateMarkDTO{Page: *body.Page, Label: deref(body.Label)})
	if err != nil {
		libraryError(w, err)
		return
	}
	httputil.WriteData(w, http.StatusCreated, m)
}

func (h *LibraryHandler) UpdateMark(w http.ResponseWriter, r *http.Request) {
	bookID, ok := bookIDParam(w, r)
	if !ok {
		return
	}
	id, ok := uuidParam[library.MarkID](w, r, "markId")
	if !ok {
		return
	}
	var body struct {
		Label *string `json:"label"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		libraryError(w, err)
		return
	}
	ownerID, _ := ownermw.OwnerID(r.Context())
	m, err := h.svc.UpdateMark(r.Context(), ownerID, bookID, id, library.UpdateMarkDTO{Label: body.Label})
	if err != nil {
		libraryError(w, err)
		return
	}
	httputil.WriteData(w, http.StatusOK, m)
}

func (h *LibraryHandler) DeleteMark(w http.ResponseWriter, r *http.Request) {
	bookID, ok := bookIDParam(w, r)
	if !ok {
		return
	}
	id, ok := uuidParam[library.MarkID](w, r, "markId")
	if !ok {
		return
	}
	ownerID, _ := ownermw.OwnerID(r.Context())
	if err := h.svc.DeleteMark(r.Context(), ownerID, bookID, id); err != nil {
		libraryError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ── Общее ───────────────────────────────────────────────────────────────────

// libraryToday — день пользователя для дат чтения; без параметра — день по
// UTC.
func libraryToday(r *http.Request) (string, error) {
	raw := r.URL.Query().Get("today")
	if raw == "" {
		return time.Now().UTC().Format(time.DateOnly), nil
	}
	return library.ParseDay("today", raw)
}

func bookIDParam(w http.ResponseWriter, r *http.Request) (library.BookID, bool) {
	return uuidParam[library.BookID](w, r, "id")
}

func uuidParam[T ~string](w http.ResponseWriter, r *http.Request, name string) (T, bool) {
	id := chi.URLParam(r, name)
	if err := validation.Var(id, name, "uuid"); err != nil {
		libraryError(w, err)
		return "", false
	}
	return T(id), true
}

func extendDeadlines(w http.ResponseWriter) {
	rc := http.NewResponseController(w)
	_ = rc.SetReadDeadline(time.Now().Add(libraryFileDeadline))
	_ = rc.SetWriteDeadline(time.Now().Add(libraryFileDeadline))
}

// pdfFileName — имя файла при скачивании: название книги без символов,
// которые ломают имя файла на диске.
func pdfFileName(title string) string {
	name := strings.Map(func(r rune) rune {
		if strings.ContainsRune(`/\:*?"<>|`, r) {
			return '-'
		}
		return r
	}, title)
	if runes := []rune(name); len(runes) > 150 {
		name = string(runes[:150])
	}
	return strings.TrimSpace(name) + ".pdf"
}

func libraryError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, library.ErrNotFound):
		writeNotFound(w, "Книга не найдена")
	case errors.Is(err, library.ErrShelfNotFound):
		writeNotFound(w, "Полка не найдена")
	case errors.Is(err, library.ErrMarkNotFound):
		writeNotFound(w, "Закладка не найдена")
	case errors.Is(err, library.ErrFileNotFound):
		writeNotFound(w, "Файл не найден")
	case errors.Is(err, library.ErrShelfNameTaken):
		httputil.WriteValidationError(w, http.StatusConflict, httputil.CodeConflict,
			"Полка с таким названием уже есть",
			[]httputil.Violation{{Field: "name", Message: "Полка с таким названием уже есть"}})
	case errors.Is(err, library.ErrFileTooLarge):
		httputil.WriteError(w, http.StatusRequestEntityTooLarge, httputil.CodePayloadTooLarge,
			fmt.Sprintf("PDF больше %d МБ", library.MaxPDFBytes>>20))
	case errors.Is(err, library.ErrQuotaExceeded):
		httputil.WriteError(w, http.StatusRequestEntityTooLarge, httputil.CodeQuotaExceeded,
			"Место для книг закончилось: удалите ненужные файлы")
	default:
		writeCommonError(w, err)
	}
}
