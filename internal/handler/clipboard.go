package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"nexus/internal/domain/clipboard"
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
		writeError(w, http.StatusBadRequest, err)
		return
	}

	c, err := h.svc.Create(r.Context(), clipboard.CreateDTO{Message: body.Message})
	if err != nil {
		httpError(w, err)
		return
	}

	writeJSON(w, http.StatusCreated, c)
}

func (h *ClipboardHandler) GetByID(w http.ResponseWriter, r *http.Request) {
	id := clipboard.ClipboardID(chi.URLParam(r, "id"))

	c, err := h.svc.GetByID(r.Context(), id)
	if err != nil {
		httpError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, c)
}

func (h *ClipboardHandler) List(w http.ResponseWriter, r *http.Request) {
	params := pagination.Params{
		Page:  intQuery(r, "page", 1),
		Limit: intQuery(r, "limit", 20),
	}

	result, err := h.svc.List(r.Context(), params)
	if err != nil {
		httpError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, result)
}

func (h *ClipboardHandler) Update(w http.ResponseWriter, r *http.Request) {
	id := clipboard.ClipboardID(chi.URLParam(r, "id"))

	var body struct {
		Message string `json:"message"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}

	c, err := h.svc.Update(r.Context(), id, clipboard.UpdateDTO{Message: body.Message})
	if err != nil {
		httpError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, c)
}

func (h *ClipboardHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id := clipboard.ClipboardID(chi.URLParam(r, "id"))

	if err := h.svc.Delete(r.Context(), id); err != nil {
		httpError(w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

func httpError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, clipboard.ErrNotFound):
		writeError(w, http.StatusNotFound, err)
	case errors.Is(err, clipboard.ErrInvalidMessage):
		writeError(w, http.StatusBadRequest, err)
	default:
		writeError(w, http.StatusInternalServerError, err)
	}
}

func intQuery(r *http.Request, key string, def int) int {
	v, err := strconv.Atoi(r.URL.Query().Get(key))
	if err != nil || v <= 0 {
		return def
	}
	return v
}
