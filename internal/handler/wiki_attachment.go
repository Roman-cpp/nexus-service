package handler

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"nexus/internal/domain/wiki"
	ownermw "nexus/internal/middleware"
	"nexus/pkg/httputil"
	"nexus/pkg/validation"
)

func (h *WikiHandler) ListAttachments(w http.ResponseWriter, r *http.Request) {
	wikiID, ok := wikiIDParam(w, r)
	if !ok {
		return
	}
	ownerID, _ := ownermw.OwnerID(r.Context())
	list, err := h.svc.ListAttachments(r.Context(), ownerID, wikiID)
	if err != nil {
		wikiError(w, err)
		return
	}
	httputil.WriteData(w, http.StatusOK, list)
}

// UploadAttachment — multipart, поле file. Имя вложения берется из имени
// файла; занятое дополняется « (2)», и итоговое имя — в ответе.
func (h *WikiHandler) UploadAttachment(w http.ResponseWriter, r *http.Request) {
	wikiID, ok := wikiIDParam(w, r)
	if !ok {
		return
	}
	// 10 МБ по мобильной сети в общие 15 секунд сервера не укладываются
	rc := http.NewResponseController(w)
	_ = rc.SetReadDeadline(time.Now().Add(2 * time.Minute))
	_ = rc.SetWriteDeadline(time.Now().Add(2 * time.Minute))

	// сверх картинки — запас на заголовки частей
	r.Body = http.MaxBytesReader(w, r.Body, wiki.MaxAttachmentBytes+1<<20)
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			wikiError(w, wiki.ErrAttachmentTooLarge)
			return
		}
		wikiError(w, validation.New("file", "Ожидается картинка в поле file (multipart/form-data)"))
		return
	}
	defer r.MultipartForm.RemoveAll()

	file, header, err := r.FormFile("file")
	if err != nil {
		wikiError(w, validation.New("file", "Выберите картинку"))
		return
	}
	defer file.Close()

	ownerID, _ := ownermw.OwnerID(r.Context())
	a, err := h.svc.UploadAttachment(r.Context(), ownerID, wikiID, header.Filename, file)
	if err != nil {
		wikiError(w, err)
		return
	}
	httputil.WriteData(w, http.StatusCreated, a)
}

// Attachment отдает байты картинки — адрес прямо в <img src>. Байты по id
// не меняются никогда (переименование их не трогает, замены нет), поэтому
// кеш долгий и неизменяемый.
//
// CSP sandbox — ради SVG: через <img> скрипты в нем и так не исполняются,
// а открытый по прямому адресу он без sandbox исполнил бы их от имени
// сайта.
func (h *WikiHandler) Attachment(w http.ResponseWriter, r *http.Request) {
	wikiID, id, ok := wikiAttachmentID(w, r)
	if !ok {
		return
	}
	ownerID, _ := ownermw.OwnerID(r.Context())
	a, content, err := h.svc.OpenAttachment(r.Context(), ownerID, wikiID, id)
	if err != nil {
		wikiError(w, err)
		return
	}
	defer content.Close()

	w.Header().Set("Content-Type", a.ContentType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; sandbox")
	w.Header().Set("Content-Disposition", "inline; "+encodeFilename(a.Name))
	w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
	w.Header().Set("ETag", strconv.Quote(string(a.ID)))
	http.ServeContent(w, r, "", a.CreatedAt, content)
}

func (h *WikiHandler) RenameAttachment(w http.ResponseWriter, r *http.Request) {
	wikiID, id, ok := wikiAttachmentID(w, r)
	if !ok {
		return
	}
	var body struct {
		Name *string `json:"name"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		wikiError(w, err)
		return
	}
	if body.Name == nil {
		wikiError(w, validation.New("name", "Укажите новое имя"))
		return
	}
	ownerID, _ := ownermw.OwnerID(r.Context())
	a, err := h.svc.RenameAttachment(r.Context(), ownerID, wikiID, id, *body.Name)
	if err != nil {
		wikiError(w, err)
		return
	}
	httputil.WriteData(w, http.StatusOK, a)
}

func (h *WikiHandler) DeleteAttachment(w http.ResponseWriter, r *http.Request) {
	wikiID, id, ok := wikiAttachmentID(w, r)
	if !ok {
		return
	}
	ownerID, _ := ownermw.OwnerID(r.Context())
	if err := h.svc.DeleteAttachment(r.Context(), ownerID, wikiID, id); err != nil {
		wikiError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// AttachmentUsage — страницы, ссылающиеся на вложение: клиент спрашивает
// перед переименованием и удалением, чтобы предупредить о сломанных ссылках.
func (h *WikiHandler) AttachmentUsage(w http.ResponseWriter, r *http.Request) {
	wikiID, id, ok := wikiAttachmentID(w, r)
	if !ok {
		return
	}
	ownerID, _ := ownermw.OwnerID(r.Context())
	refs, err := h.svc.AttachmentUsage(r.Context(), ownerID, wikiID, id)
	if err != nil {
		wikiError(w, err)
		return
	}
	httputil.WriteData(w, http.StatusOK, refs)
}

// AttachmentsQuota — место под картинки во всех вики пользователя.
func (h *WikiHandler) AttachmentsQuota(w http.ResponseWriter, r *http.Request) {
	ownerID, _ := ownermw.OwnerID(r.Context())
	q, err := h.svc.AttachmentsQuota(r.Context(), ownerID)
	if err != nil {
		wikiError(w, err)
		return
	}
	httputil.WriteData(w, http.StatusOK, q)
}

func wikiAttachmentID(w http.ResponseWriter, r *http.Request) (wiki.WikiID, wiki.AttachmentID, bool) {
	wikiID, ok := wikiIDParam(w, r)
	if !ok {
		return "", "", false
	}
	id := chi.URLParam(r, "attachmentId")
	if err := validation.Var(id, "attachment_id", "uuid"); err != nil {
		wikiError(w, err)
		return "", "", false
	}
	return wikiID, wiki.AttachmentID(id), true
}

// attachmentError — ошибки вложений; false — это не они.
func attachmentError(w http.ResponseWriter, err error) bool {
	switch {
	case errors.Is(err, wiki.ErrAttachmentNotFound):
		writeNotFound(w, "Картинка не найдена")
	case errors.Is(err, wiki.ErrAttachmentNameTaken):
		httputil.WriteValidationError(w, http.StatusConflict, httputil.CodeConflict,
			"Картинка с таким именем в этой вики уже есть",
			[]httputil.Violation{{Field: "name", Message: "Картинка с таким именем в этой вики уже есть"}})
	case errors.Is(err, wiki.ErrAttachmentTooLarge):
		httputil.WriteError(w, http.StatusRequestEntityTooLarge, httputil.CodePayloadTooLarge,
			fmt.Sprintf("Картинка больше %d МБ", wiki.MaxAttachmentBytes>>20))
	case errors.Is(err, wiki.ErrQuotaExceeded):
		httputil.WriteError(w, http.StatusRequestEntityTooLarge, httputil.CodeQuotaExceeded,
			"Место для картинок вики закончилось: удалите ненужные")
	default:
		return false
	}
	return true
}
