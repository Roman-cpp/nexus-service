package handler

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"

	"nexus/internal/domain/catalog"
	ownermw "nexus/internal/middleware"
	"nexus/pkg/httputil"
)

type CatalogHandler struct {
	svc catalog.Service
}

func NewCatalogHandler(svc catalog.Service) *CatalogHandler {
	return &CatalogHandler{svc: svc}
}

func (h *CatalogHandler) Create(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name     string  `json:"name"`
		ParentID *string `json:"parent_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, httputil.CodeValidationError, err.Error())
		return
	}

	ownerID, _ := ownermw.OwnerID(r.Context())
	c, err := h.svc.Create(r.Context(), ownerID, &catalog.CreateDTO{
		Name:     body.Name,
		ParentID: parentIDParam(body.ParentID),
	})
	if err != nil {
		catalogError(w, err)
		return
	}

	httputil.WriteData(w, http.StatusCreated, c)
}

func (h *CatalogHandler) GetByID(w http.ResponseWriter, r *http.Request) {
	id := catalog.CatalogID(chi.URLParam(r, "id"))
	ownerID, _ := ownermw.OwnerID(r.Context())

	c, err := h.svc.GetByID(r.Context(), ownerID, id)
	if err != nil {
		catalogError(w, err)
		return
	}

	httputil.WriteData(w, http.StatusOK, c)
}

func (h *CatalogHandler) ListByParent(w http.ResponseWriter, r *http.Request) {
	var parentID *catalog.CatalogID
	if v := r.URL.Query().Get("parent_id"); v != "" {
		id := catalog.CatalogID(v)
		parentID = &id
	}

	ownerID, _ := ownermw.OwnerID(r.Context())
	catalogs, err := h.svc.ListByParent(r.Context(), ownerID, parentID)
	if err != nil {
		catalogError(w, err)
		return
	}

	httputil.WriteData(w, http.StatusOK, catalogs)
}

func (h *CatalogHandler) Update(w http.ResponseWriter, r *http.Request) {
	id := catalog.CatalogID(chi.URLParam(r, "id"))

	var body struct {
		Name     *string         `json:"name"`
		ParentID json.RawMessage `json:"parent_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, httputil.CodeValidationError, err.Error())
		return
	}

	dto := catalog.UpdateDTO{Name: body.Name}

	// у parent_id значимы три состояния: поля нет — каталог остаётся на
	// месте, явный null — переезжает в корень, строка — к конкретному
	// родителю. Отличить их можно только по сырым байтам: nil-указатель
	// склеил бы «не трогать» и «в корень» в одно.
	if len(body.ParentID) > 0 {
		dto.Move = true
		if string(body.ParentID) != "null" {
			var raw string
			if err := json.Unmarshal(body.ParentID, &raw); err != nil || raw == "" {
				httputil.WriteError(w, http.StatusBadRequest, httputil.CodeValidationError,
					"invalid parent_id: expected id string or null")
				return
			}
			parentID := catalog.CatalogID(raw)
			dto.ParentID = &parentID
		}
	}

	ownerID, _ := ownermw.OwnerID(r.Context())
	c, err := h.svc.Update(r.Context(), ownerID, id, &dto)
	if err != nil {
		catalogError(w, err)
		return
	}

	httputil.WriteData(w, http.StatusOK, c)
}

func (h *CatalogHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id := catalog.CatalogID(chi.URLParam(r, "id"))
	ownerID, _ := ownermw.OwnerID(r.Context())

	if err := h.svc.Delete(r.Context(), ownerID, id); err != nil {
		catalogError(w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func parentIDParam(v *string) *catalog.CatalogID {
	if v == nil || *v == "" {
		return nil
	}
	id := catalog.CatalogID(*v)
	return &id
}

func catalogError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, catalog.ErrNotFound):
		httputil.WriteError(w, http.StatusNotFound, httputil.CodeNotFound, err.Error())
	case errors.Is(err, catalog.ErrInvalidName),
		errors.Is(err, catalog.ErrCyclicParent),
		errors.Is(err, catalog.ErrEmptyUpdate):
		httputil.WriteError(w, http.StatusBadRequest, httputil.CodeValidationError, err.Error())
	case errors.Is(err, catalog.ErrNameTaken):
		httputil.WriteError(w, http.StatusConflict, httputil.CodeConflict, err.Error())
	case errors.Is(err, catalog.ErrCatalogNotEmpty):
		httputil.WriteError(w, http.StatusConflict, httputil.CodeConflict, err.Error())
	default:
		httputil.WriteError(w, http.StatusInternalServerError, httputil.CodeInternalError, err.Error())
	}
}
