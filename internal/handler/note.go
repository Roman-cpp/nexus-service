package handler

import (
	"errors"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"nexus/internal/domain/note"
	ownermw "nexus/internal/middleware"
	"nexus/pkg/httputil"
)

type NoteHandler struct {
	svc note.Service
}

func NewNoteHandler(svc note.Service) *NoteHandler {
	return &NoteHandler{svc: svc}
}

// noteBody тело запроса. Указатели различают «поле не передано» и «передано
// пустым»: PATCH с "title": "" очищает заголовок, а не пропускает поле.
type noteBody struct {
	Title   *string `json:"title"`
	Content *string `json:"content"`
}

func (h *NoteHandler) Create(w http.ResponseWriter, r *http.Request) {
	var body noteBody
	if err := decodeJSON(w, r, &body); err != nil {
		noteError(w, err)
		return
	}

	ownerID, _ := ownermw.OwnerID(r.Context())
	n, err := h.svc.Create(r.Context(), ownerID, note.CreateDTO{
		Title:   deref(body.Title),
		Content: deref(body.Content),
	})
	if err != nil {
		noteError(w, err)
		return
	}

	httputil.WriteJSON(w, http.StatusCreated, httputil.Response{Data: n})
}

func (h *NoteHandler) GetByID(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := requireUUID(id); err != nil {
		noteError(w, err)
		return
	}

	ownerID, _ := ownermw.OwnerID(r.Context())
	n, err := h.svc.GetByID(r.Context(), ownerID, note.NoteID(id))
	if err != nil {
		noteError(w, err)
		return
	}

	httputil.WriteJSON(w, http.StatusOK, httputil.Response{Data: n})
}

func (h *NoteHandler) List(w http.ResponseWriter, r *http.Request) {
	params, err := paginationParams(r)
	if err != nil {
		noteError(w, err)
		return
	}

	// пустой запрос после trim — то же самое, что отсутствие поиска
	filter := note.Filter{Query: strings.TrimSpace(r.URL.Query().Get("q"))}

	ownerID, _ := ownermw.OwnerID(r.Context())
	result, err := h.svc.List(r.Context(), ownerID, filter, params)
	if err != nil {
		noteError(w, err)
		return
	}

	httputil.WriteJSON(w, http.StatusOK, httputil.PaginationResponse{
		Data: result.Items,
		Pagination: &httputil.Pagination{
			Total:      result.Total,
			Page:       result.Page,
			Limit:      result.Limit,
			TotalPages: result.TotalPages,
		},
	})
}

func (h *NoteHandler) Update(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := requireUUID(id); err != nil {
		noteError(w, err)
		return
	}

	var body noteBody
	if err := decodeJSON(w, r, &body); err != nil {
		noteError(w, err)
		return
	}

	ownerID, _ := ownermw.OwnerID(r.Context())
	n, err := h.svc.Update(r.Context(), ownerID, note.NoteID(id), note.UpdateDTO{
		Title:   body.Title,
		Content: body.Content,
	})
	if err != nil {
		noteError(w, err)
		return
	}

	httputil.WriteJSON(w, http.StatusOK, httputil.Response{Data: n})
}

func (h *NoteHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := requireUUID(id); err != nil {
		noteError(w, err)
		return
	}

	ownerID, _ := ownermw.OwnerID(r.Context())
	if err := h.svc.Delete(r.Context(), ownerID, note.NoteID(id)); err != nil {
		noteError(w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// Share включает публичный доступ и возвращает заметку с токеном: фронту нужен
// весь объект, чтобы обновить состояние в списке одним ответом.
func (h *NoteHandler) Share(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := requireUUID(id); err != nil {
		noteError(w, err)
		return
	}

	ownerID, _ := ownermw.OwnerID(r.Context())
	n, err := h.svc.Share(r.Context(), ownerID, note.NoteID(id))
	if err != nil {
		noteError(w, err)
		return
	}

	httputil.WriteJSON(w, http.StatusOK, httputil.Response{Data: n})
}

func (h *NoteHandler) Unshare(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := requireUUID(id); err != nil {
		noteError(w, err)
		return
	}

	ownerID, _ := ownermw.OwnerID(r.Context())
	if err := h.svc.Unshare(r.Context(), ownerID, note.NoteID(id)); err != nil {
		noteError(w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// GetPublic отдает заметку по публичной ссылке. Владельца в контексте нет:
// маршрут живет вне группы RequireOwner.
func (h *NoteHandler) GetPublic(w http.ResponseWriter, r *http.Request) {
	token := chi.URLParam(r, "token")
	// формат проверяем до похода в базу, как requireUUID у приватных роутов.
	// 404, а не 400: снаружи «мусорный токен» и «такой ссылки нет» должны быть
	// неразличимы
	if !note.IsShareTokenFormat(token) {
		writeNotFound(w, "Заметка не найдена")
		return
	}

	n, err := h.svc.GetPublic(r.Context(), note.ShareToken(token))
	if err != nil {
		noteError(w, err)
		return
	}

	// ссылку рассылают в мессенджерах, оттуда ее подхватывают краулеры.
	// «Публичная» тут значит «доступна по ссылке», а не «ищется в поиске»
	w.Header().Set("X-Robots-Tag", "noindex, nofollow")
	// правка заметки должна доезжать до получателя по F5, поэтому no-cache,
	// а не долгоживущий кеш
	w.Header().Set("Cache-Control", "no-cache")

	httputil.WriteJSON(w, http.StatusOK, httputil.Response{Data: n})
}

func noteError(w http.ResponseWriter, err error) {
	if errors.Is(err, note.ErrNotFound) {
		writeNotFound(w, "Заметка не найдена")
		return
	}
	writeCommonError(w, err)
}
