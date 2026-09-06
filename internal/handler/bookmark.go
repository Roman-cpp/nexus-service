package handler

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"

	"nexus/internal/domain/bookmark"
	ownermw "nexus/internal/middleware"
	"nexus/pkg/httputil"
	"nexus/pkg/pagination"
)

type BookmarkHandler struct {
	svc bookmark.Service
}

func NewBookmarkHandler(svc bookmark.Service) *BookmarkHandler {
	return &BookmarkHandler{svc: svc}
}

type bookmarkBody struct {
	URL         string   `json:"url"`
	Title       string   `json:"title"`
	Description string   `json:"description"`
	GroupID     *string  `json:"group_id"`
	Tags        []string `json:"tags"`
}

func (b bookmarkBody) groupID() *bookmark.GroupID {
	if b.GroupID == nil || *b.GroupID == "" {
		return nil
	}
	id := bookmark.GroupID(*b.GroupID)
	return &id
}

func (h *BookmarkHandler) Create(w http.ResponseWriter, r *http.Request) {
	var body bookmarkBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, httputil.CodeValidationError, err.Error())
		return
	}

	ownerID, _ := ownermw.OwnerID(r.Context())
	b, err := h.svc.Create(r.Context(), ownerID, bookmark.CreateDTO{
		URL:         body.URL,
		Title:       body.Title,
		Description: body.Description,
		GroupID:     body.groupID(),
		TagNames:    body.Tags,
	})
	if err != nil {
		bookmarkError(w, err)
		return
	}

	httputil.WriteData(w, http.StatusCreated, b)
}

func (h *BookmarkHandler) GetByID(w http.ResponseWriter, r *http.Request) {
	id := bookmark.BookmarkID(chi.URLParam(r, "id"))
	ownerID, _ := ownermw.OwnerID(r.Context())

	b, err := h.svc.GetByID(r.Context(), ownerID, id)
	if err != nil {
		bookmarkError(w, err)
		return
	}

	httputil.WriteData(w, http.StatusOK, b)
}

func (h *BookmarkHandler) List(w http.ResponseWriter, r *http.Request) {
	filter := bookmark.Filter{
		GroupID: bookmark.GroupID(r.URL.Query().Get("group_id")),
		Tag:     r.URL.Query().Get("tag"),
	}
	params := pagination.Params{
		Page:  intQuery(r, "page", 1),
		Limit: intQuery(r, "limit", 20),
	}

	ownerID, _ := ownermw.OwnerID(r.Context())
	result, err := h.svc.List(r.Context(), ownerID, filter, params)
	if err != nil {
		bookmarkError(w, err)
		return
	}

	httputil.WritePagination(w, http.StatusOK, result.Items, &httputil.Pagination{
		Total:      result.Total,
		Page:       result.Page,
		Limit:      result.Limit,
		TotalPages: result.TotalPages,
	}, nil)
}

func (h *BookmarkHandler) Update(w http.ResponseWriter, r *http.Request) {
	id := bookmark.BookmarkID(chi.URLParam(r, "id"))

	var body bookmarkBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, httputil.CodeValidationError, err.Error())
		return
	}

	ownerID, _ := ownermw.OwnerID(r.Context())
	b, err := h.svc.Update(r.Context(), ownerID, id, bookmark.UpdateDTO{
		URL:         body.URL,
		Title:       body.Title,
		Description: body.Description,
		GroupID:     body.groupID(),
		TagNames:    body.Tags,
	})
	if err != nil {
		bookmarkError(w, err)
		return
	}

	httputil.WriteData(w, http.StatusOK, b)
}

func (h *BookmarkHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id := bookmark.BookmarkID(chi.URLParam(r, "id"))
	ownerID, _ := ownermw.OwnerID(r.Context())

	if err := h.svc.Delete(r.Context(), ownerID, id); err != nil {
		bookmarkError(w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *BookmarkHandler) CreateGroup(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, httputil.CodeValidationError, err.Error())
		return
	}

	ownerID, _ := ownermw.OwnerID(r.Context())
	g, err := h.svc.CreateGroup(r.Context(), ownerID, bookmark.CreateGroupDTO{Name: body.Name})
	if err != nil {
		bookmarkError(w, err)
		return
	}

	httputil.WriteData(w, http.StatusCreated, g)
}

func (h *BookmarkHandler) GetGroupByID(w http.ResponseWriter, r *http.Request) {
	id := bookmark.GroupID(chi.URLParam(r, "id"))
	ownerID, _ := ownermw.OwnerID(r.Context())

	g, err := h.svc.GetGroupByID(r.Context(), ownerID, id)
	if err != nil {
		bookmarkError(w, err)
		return
	}

	httputil.WriteData(w, http.StatusOK, g)
}

func (h *BookmarkHandler) ListGroups(w http.ResponseWriter, r *http.Request) {
	ownerID, _ := ownermw.OwnerID(r.Context())
	groups, err := h.svc.ListGroups(r.Context(), ownerID)
	if err != nil {
		bookmarkError(w, err)
		return
	}

	httputil.WriteData(w, http.StatusOK, groups)
}

func (h *BookmarkHandler) UpdateGroup(w http.ResponseWriter, r *http.Request) {
	id := bookmark.GroupID(chi.URLParam(r, "id"))

	var body struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, httputil.CodeValidationError, err.Error())
		return
	}

	ownerID, _ := ownermw.OwnerID(r.Context())
	g, err := h.svc.UpdateGroup(r.Context(), ownerID, id, bookmark.UpdateGroupDTO{Name: body.Name})
	if err != nil {
		bookmarkError(w, err)
		return
	}

	httputil.WriteData(w, http.StatusOK, g)
}

func (h *BookmarkHandler) DeleteGroup(w http.ResponseWriter, r *http.Request) {
	id := bookmark.GroupID(chi.URLParam(r, "id"))
	ownerID, _ := ownermw.OwnerID(r.Context())

	if err := h.svc.DeleteGroup(r.Context(), ownerID, id); err != nil {
		bookmarkError(w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *BookmarkHandler) CreateTag(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, httputil.CodeValidationError, err.Error())
		return
	}

	ownerID, _ := ownermw.OwnerID(r.Context())
	t, err := h.svc.CreateTag(r.Context(), ownerID, bookmark.CreateTagDTO{Name: body.Name})
	if err != nil {
		bookmarkError(w, err)
		return
	}

	httputil.WriteData(w, http.StatusCreated, t)
}

func (h *BookmarkHandler) ListTags(w http.ResponseWriter, r *http.Request) {
	ownerID, _ := ownermw.OwnerID(r.Context())
	tags, err := h.svc.ListTags(r.Context(), ownerID)
	if err != nil {
		bookmarkError(w, err)
		return
	}

	httputil.WriteData(w, http.StatusOK, tags)
}

func (h *BookmarkHandler) DeleteTag(w http.ResponseWriter, r *http.Request) {
	id := bookmark.TagID(chi.URLParam(r, "id"))
	ownerID, _ := ownermw.OwnerID(r.Context())

	if err := h.svc.DeleteTag(r.Context(), ownerID, id); err != nil {
		bookmarkError(w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func bookmarkError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, bookmark.ErrNotFound),
		errors.Is(err, bookmark.ErrGroupNotFound),
		errors.Is(err, bookmark.ErrTagNotFound):
		httputil.WriteError(w, http.StatusNotFound, httputil.CodeNotFound, err.Error())
	case errors.Is(err, bookmark.ErrInvalidURL),
		errors.Is(err, bookmark.ErrInvalidTitle),
		errors.Is(err, bookmark.ErrInvalidName):
		httputil.WriteError(w, http.StatusBadRequest, httputil.CodeValidationError, err.Error())
	case errors.Is(err, bookmark.ErrNameTaken):
		httputil.WriteError(w, http.StatusConflict, httputil.CodeConflict, err.Error())
	default:
		httputil.WriteError(w, http.StatusInternalServerError, httputil.CodeInternalError, err.Error())
	}
}
