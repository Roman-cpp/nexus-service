package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"nexus/internal/domain/clipboard"
	ownermw "nexus/internal/middleware"
	"nexus/pkg/httputil"
	"nexus/pkg/pagination"
)

type ClipboardHandler struct {
	svc clipboard.Service
}

func NewClipboardHandler(svc clipboard.Service) *ClipboardHandler {
	return &ClipboardHandler{svc: svc}
}

func (h *ClipboardHandler) Create(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Message string `json:"message"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err)
		return
	}

	ownerID, _ := ownermw.OwnerID(r.Context())
	c, err := h.svc.Create(r.Context(), ownerID, clipboard.CreateDTO{Message: body.Message})
	if err != nil {
		clipboardError(w, err)
		return
	}

	httputil.WriteJSON(w, http.StatusCreated, httputil.Response{Data: c})
}

func (h *ClipboardHandler) GetByID(w http.ResponseWriter, r *http.Request) {
	id := clipboard.ClipboardID(chi.URLParam(r, "id"))
	ownerID, _ := ownermw.OwnerID(r.Context())

	c, err := h.svc.GetByID(r.Context(), ownerID, id)
	if err != nil {
		clipboardError(w, err)
		return
	}

	httputil.WriteJSON(w, http.StatusOK, c)
}

func (h *ClipboardHandler) List(w http.ResponseWriter, r *http.Request) {
	params := pagination.Params{
		Page:  intQuery(r, "page", 1),
		Limit: intQuery(r, "limit", 20),
	}

	ownerID, _ := ownermw.OwnerID(r.Context())
	result, err := h.svc.List(r.Context(), ownerID, params)
	if err != nil {
		clipboardError(w, err)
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

func (h *ClipboardHandler) Update(w http.ResponseWriter, r *http.Request) {
	id := clipboard.ClipboardID(chi.URLParam(r, "id"))

	var body struct {
		Message string `json:"message"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err)
		return
	}

	ownerID, _ := ownermw.OwnerID(r.Context())
	c, err := h.svc.Update(r.Context(), ownerID, id, clipboard.UpdateDTO{Message: body.Message})
	if err != nil {
		clipboardError(w, err)
		return
	}

	httputil.WriteJSON(w, http.StatusOK, c)
}

func (h *ClipboardHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id := clipboard.ClipboardID(chi.URLParam(r, "id"))
	ownerID, _ := ownermw.OwnerID(r.Context())

	if err := h.svc.Delete(r.Context(), ownerID, id); err != nil {
		clipboardError(w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func clipboardError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, clipboard.ErrNotFound):
		httputil.WriteError(w, http.StatusNotFound, err)
	case errors.Is(err, clipboard.ErrInvalidMessage):
		httputil.WriteError(w, http.StatusBadRequest, err)
	default:
		httputil.WriteError(w, http.StatusInternalServerError, err)
	}
}

func intQuery(r *http.Request, key string, def int) int {
	v, err := strconv.Atoi(r.URL.Query().Get(key))
	if err != nil || v <= 0 {
		return def
	}
	return v
}
