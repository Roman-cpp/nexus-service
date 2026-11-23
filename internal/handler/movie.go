package handler

import (
	"errors"
	"net/http"
	"strconv"

	"nexus/internal/domain/movie"
	ownermw "nexus/internal/middleware"
	"nexus/pkg/httputil"
)

type MovieHandler struct {
	svc movie.Service
}

func NewMovieHandler(svc movie.Service) *MovieHandler {
	return &MovieHandler{svc: svc}
}

// movieBody тело фильма. Указатели различают «не передано» и «пусто»; у
// года null осмыслен — «очистить».
type movieBody struct {
	Title       *string             `json:"title"`
	Description *string             `json:"description"`
	Links       *[]movie.Link       `json:"links"`
	Status      *movie.Status       `json:"status"`
	Year        movie.Nullable[int] `json:"year"`
}

func (h *MovieHandler) List(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	filter, err := movie.ParseListFilter(q.Get("q"), q.Get("status"), q.Get("sort"))
	if err != nil {
		movieError(w, err)
		return
	}
	ownerID, _ := ownermw.OwnerID(r.Context())
	list, err := h.svc.List(r.Context(), ownerID, filter)
	if err != nil {
		movieError(w, err)
		return
	}
	httputil.WriteData(w, http.StatusOK, list)
}

func (h *MovieHandler) Create(w http.ResponseWriter, r *http.Request) {
	var body movieBody
	if err := decodeJSON(w, r, &body); err != nil {
		movieError(w, err)
		return
	}
	dto := movie.CreateDTO{
		Title:       deref(body.Title),
		Description: deref(body.Description),
		Year:        body.Year.Value,
	}
	if body.Links != nil {
		dto.Links = *body.Links
	}
	if body.Status != nil {
		dto.Status = *body.Status
	}
	ownerID, _ := ownermw.OwnerID(r.Context())
	m, err := h.svc.Create(r.Context(), ownerID, dto)
	if err != nil {
		movieError(w, err)
		return
	}
	httputil.WriteData(w, http.StatusCreated, m)
}

func (h *MovieHandler) Get(w http.ResponseWriter, r *http.Request) {
	id, ok := movieIDParam(w, r)
	if !ok {
		return
	}
	ownerID, _ := ownermw.OwnerID(r.Context())
	m, err := h.svc.Get(r.Context(), ownerID, id)
	if err != nil {
		movieError(w, err)
		return
	}
	httputil.WriteData(w, http.StatusOK, m)
}

func (h *MovieHandler) Update(w http.ResponseWriter, r *http.Request) {
	id, ok := movieIDParam(w, r)
	if !ok {
		return
	}
	var body movieBody
	if err := decodeJSON(w, r, &body); err != nil {
		movieError(w, err)
		return
	}
	ownerID, _ := ownermw.OwnerID(r.Context())
	m, err := h.svc.Update(r.Context(), ownerID, id, movie.UpdateDTO{
		Title:       body.Title,
		Description: body.Description,
		Links:       body.Links,
		Status:      body.Status,
		Year:        body.Year,
	})
	if err != nil {
		movieError(w, err)
		return
	}
	httputil.WriteData(w, http.StatusOK, m)
}

func (h *MovieHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id, ok := movieIDParam(w, r)
	if !ok {
		return
	}
	ownerID, _ := ownermw.OwnerID(r.Context())
	if err := h.svc.Delete(r.Context(), ownerID, id); err != nil {
		movieError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// SetPoster — байты картинки прямо в теле, как фото контакта.
func (h *MovieHandler) SetPoster(w http.ResponseWriter, r *http.Request) {
	id, ok := movieIDParam(w, r)
	if !ok {
		return
	}
	ownerID, _ := ownermw.OwnerID(r.Context())
	m, err := h.svc.SetPoster(r.Context(), ownerID, id, r.Body)
	if err != nil {
		movieError(w, err)
		return
	}
	httputil.WriteData(w, http.StatusOK, m)
}

func (h *MovieHandler) DeletePoster(w http.ResponseWriter, r *http.Request) {
	id, ok := movieIDParam(w, r)
	if !ok {
		return
	}
	ownerID, _ := ownermw.OwnerID(r.Context())
	m, err := h.svc.DeletePoster(r.Context(), ownerID, id)
	if err != nil {
		movieError(w, err)
		return
	}
	httputil.WriteData(w, http.StatusOK, m)
}

// Poster отдает постер. Клиент добавляет к адресу ?v=<poster_version>, и
// новый постер — это новый адрес, поэтому кеш долгий и неизменяемый.
func (h *MovieHandler) Poster(w http.ResponseWriter, r *http.Request) {
	id, ok := movieIDParam(w, r)
	if !ok {
		return
	}
	ownerID, _ := ownermw.OwnerID(r.Context())
	rc, contentType, m, err := h.svc.Poster(r.Context(), ownerID, id)
	if err != nil {
		movieError(w, err)
		return
	}
	defer rc.Close()

	w.Header().Set("Content-Type", contentType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
	w.Header().Set("ETag", strconv.Quote(strconv.FormatInt(m.PosterVersion, 10)))
	http.ServeContent(w, r, "", m.UpdatedAt, rc)
}

func movieIDParam(w http.ResponseWriter, r *http.Request) (movie.ID, bool) {
	id, ok := uuidParam[movie.ID](w, r, "id")
	return id, ok
}

func movieError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, movie.ErrNotFound):
		writeNotFound(w, "Фильм не найден")
	case errors.Is(err, movie.ErrNoPoster):
		writeNotFound(w, "У фильма нет постера")
	default:
		writeCommonError(w, err)
	}
}
