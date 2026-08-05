package handler

import (
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"

	"nexus/internal/domain/task"
	ownermw "nexus/internal/middleware"
	"nexus/pkg/httputil"
)

type TaskHandler struct {
	svc task.Service
}

func NewTaskHandler(svc task.Service) *TaskHandler {
	return &TaskHandler{svc: svc}
}

// taskBody тело запроса. Указатели различают «поле не передано» и «передано
// пустым»: PATCH с "description": "" очищает описание, а не пропускает поле.
type taskBody struct {
	Title       *string `json:"title"`
	Description *string `json:"description"`
	Status      *string `json:"status"`
}

func (b taskBody) status() (*task.Status, error) {
	if b.Status == nil {
		return nil, nil
	}
	s, err := task.ParseStatus(*b.Status)
	if err != nil {
		return nil, err
	}
	return &s, nil
}

func (h *TaskHandler) Create(w http.ResponseWriter, r *http.Request) {
	var body taskBody
	if err := decodeJSON(w, r, &body); err != nil {
		taskError(w, err)
		return
	}

	status, err := body.status()
	if err != nil {
		taskError(w, err)
		return
	}

	ownerID, _ := ownermw.OwnerID(r.Context())
	t, err := h.svc.Create(r.Context(), ownerID, task.CreateDTO{
		Title:       deref(body.Title),
		Description: deref(body.Description),
		Status:      status,
	})
	if err != nil {
		taskError(w, err)
		return
	}

	httputil.WriteJSON(w, http.StatusCreated, httputil.Response{Data: t})
}

func (h *TaskHandler) GetByID(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := requireUUID(id); err != nil {
		taskError(w, err)
		return
	}

	ownerID, _ := ownermw.OwnerID(r.Context())
	t, err := h.svc.GetByID(r.Context(), ownerID, task.TaskID(id))
	if err != nil {
		taskError(w, err)
		return
	}

	httputil.WriteJSON(w, http.StatusOK, httputil.Response{Data: t})
}

func (h *TaskHandler) List(w http.ResponseWriter, r *http.Request) {
	params, err := paginationParams(r)
	if err != nil {
		taskError(w, err)
		return
	}

	var filter task.Filter
	// неизвестный статус — 400, а не тихий игнор фильтра
	if raw := r.URL.Query().Get("status"); raw != "" {
		status, err := task.ParseStatus(raw)
		if err != nil {
			taskError(w, err)
			return
		}
		filter.Status = &status
	}

	ownerID, _ := ownermw.OwnerID(r.Context())
	result, err := h.svc.List(r.Context(), ownerID, filter, params)
	if err != nil {
		taskError(w, err)
		return
	}

	httputil.WriteJSON(w, http.StatusOK, httputil.PaginationResponse{
		Data: result.Page.Items,
		Pagination: &httputil.Pagination{
			Total:      result.Page.Total,
			Page:       result.Page.Page,
			Limit:      result.Page.Limit,
			TotalPages: result.Page.TotalPages,
		},
		Counts: result.Counts,
	})
}

func (h *TaskHandler) Update(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := requireUUID(id); err != nil {
		taskError(w, err)
		return
	}

	var body taskBody
	if err := decodeJSON(w, r, &body); err != nil {
		taskError(w, err)
		return
	}

	status, err := body.status()
	if err != nil {
		taskError(w, err)
		return
	}

	ownerID, _ := ownermw.OwnerID(r.Context())
	t, err := h.svc.Update(r.Context(), ownerID, task.TaskID(id), task.UpdateDTO{
		Title:       body.Title,
		Description: body.Description,
		Status:      status,
	})
	if err != nil {
		taskError(w, err)
		return
	}

	httputil.WriteJSON(w, http.StatusOK, httputil.Response{Data: t})
}

func (h *TaskHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := requireUUID(id); err != nil {
		taskError(w, err)
		return
	}

	ownerID, _ := ownermw.OwnerID(r.Context())
	if err := h.svc.Delete(r.Context(), ownerID, task.TaskID(id)); err != nil {
		taskError(w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func taskError(w http.ResponseWriter, err error) {
	if errors.Is(err, task.ErrNotFound) {
		writeNotFound(w, "Задача не найдена")
		return
	}
	writeCommonError(w, err)
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
