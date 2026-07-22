package handler

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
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
		httputil.WriteError(w, http.StatusBadRequest, err)
		return
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err)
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
			httputil.WriteError(w, http.StatusBadRequest, fmt.Errorf("invalid expires_at: use RFC3339 format"))
			return
		}
		dto.ExpiresAt = &t
	}

	if v := r.FormValue("max_downloads"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n <= 0 {
			httputil.WriteError(w, http.StatusBadRequest, fmt.Errorf("invalid max_downloads"))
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

	httputil.WriteJSON(w, http.StatusCreated, httputil.Response{Data: f})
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
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, result.FileName))
	w.Header().Set("Content-Length", strconv.FormatInt(result.Size, 10))
	w.WriteHeader(http.StatusOK)
	io.Copy(w, result.Reader) //nolint:errcheck
}

func (h *FileShareHandler) GetByID(w http.ResponseWriter, r *http.Request) {
	id := fileshare.FileShareID(chi.URLParam(r, "id"))
	ownerID, _ := ownermw.OwnerID(r.Context())

	f, err := h.svc.GetByID(r.Context(), ownerID, id)
	if err != nil {
		fileshareError(w, err)
		return
	}

	httputil.WriteJSON(w, http.StatusOK, httputil.Response{Data: f})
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
		httputil.WriteError(w, http.StatusNotFound, err)
	case errors.Is(err, fileshare.ErrExpired):
		httputil.WriteError(w, http.StatusGone, err)
	case errors.Is(err, fileshare.ErrDownloadLimitReached):
		httputil.WriteError(w, http.StatusForbidden, err)
	case errors.Is(err, fileshare.ErrFileTooLarge):
		httputil.WriteError(w, http.StatusRequestEntityTooLarge, err)
	case errors.Is(err, fileshare.ErrInvalidFileName):
		httputil.WriteError(w, http.StatusBadRequest, err)
	default:
		httputil.WriteError(w, http.StatusInternalServerError, err)
	}
}
