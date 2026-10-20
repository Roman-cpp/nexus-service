package handler

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"nexus/internal/domain/channel"
	"nexus/internal/domain/company"
	ownermw "nexus/internal/middleware"
	"nexus/internal/service"
	"nexus/pkg/httputil"
	"nexus/pkg/validation"
)

type CompanyHandler struct {
	svc *service.CompanyService
}

func NewCompanyHandler(svc *service.CompanyService) *CompanyHandler {
	return &CompanyHandler{svc: svc}
}

type companyBody struct {
	Name        string              `json:"name"`
	Website     string              `json:"website"`
	Industry    string              `json:"industry"`
	Description string              `json:"description"`
	Phones      []channel.Channel   `json:"phones"`
	Emails      []channel.Channel   `json:"emails"`
	Messengers  []channel.Messenger `json:"messengers"`
	Addresses   []channel.Channel   `json:"addresses"`
	Tags        []string            `json:"tags"`
	Relation    string              `json:"relation"`
	Requisites  company.Requisites  `json:"requisites"`
}

func (b companyBody) fields() company.Fields {
	return company.Fields{
		Name: b.Name, Website: b.Website, Industry: b.Industry, Description: b.Description,
		Phones: b.Phones, Emails: b.Emails, Messengers: b.Messengers, Addresses: b.Addresses,
		Tags: b.Tags, Relation: company.Relation(b.Relation), Requisites: b.Requisites,
	}
}

type interactionBody struct {
	HappenedOn string  `json:"happened_on"`
	Kind       string  `json:"kind"`
	Text       string  `json:"text"`
	ContactID  *string `json:"contact_id"`
}

func (b interactionBody) fields() company.InteractionFields {
	return company.InteractionFields{HappenedOn: b.HappenedOn, Kind: b.Kind, Text: b.Text, ContactID: b.ContactID}
}

func (h *CompanyHandler) Create(w http.ResponseWriter, r *http.Request) {
	var body companyBody
	if err := decodeJSON(w, r, &body); err != nil {
		companyError(w, err)
		return
	}
	ownerID, _ := ownermw.OwnerID(r.Context())
	c, err := h.svc.Create(r.Context(), ownerID, body.fields())
	if err != nil {
		companyError(w, err)
		return
	}
	httputil.WriteData(w, http.StatusCreated, c)
}

func (h *CompanyHandler) GetByID(w http.ResponseWriter, r *http.Request) {
	id, ok := companyIDParam(w, r)
	if !ok {
		return
	}
	ownerID, _ := ownermw.OwnerID(r.Context())
	d, err := h.svc.GetByID(r.Context(), ownerID, id)
	if err != nil {
		companyError(w, err)
		return
	}
	httputil.WriteData(w, http.StatusOK, d)
}

func (h *CompanyHandler) List(w http.ResponseWriter, r *http.Request) {
	params, err := paginationParams(r)
	if err != nil {
		companyError(w, err)
		return
	}
	q := r.URL.Query()
	ownerID, _ := ownermw.OwnerID(r.Context())
	result, err := h.svc.List(r.Context(), ownerID, company.Filter{
		Query:    strings.TrimSpace(q.Get("q")),
		Tag:      strings.TrimSpace(q.Get("tag")),
		Relation: strings.TrimSpace(q.Get("relation")),
	}, params)
	if err != nil {
		companyError(w, err)
		return
	}
	httputil.WritePagination(w, http.StatusOK, result.Items, &httputil.Pagination{
		Total: result.Total, Page: result.Page, Limit: result.Limit, TotalPages: result.TotalPages,
	}, nil)
}

func (h *CompanyHandler) Tags(w http.ResponseWriter, r *http.Request) {
	ownerID, _ := ownermw.OwnerID(r.Context())
	tags, err := h.svc.ListTags(r.Context(), ownerID)
	if err != nil {
		companyError(w, err)
		return
	}
	httputil.WriteData(w, http.StatusOK, tags)
}

func (h *CompanyHandler) Replace(w http.ResponseWriter, r *http.Request) {
	id, ok := companyIDParam(w, r)
	if !ok {
		return
	}
	var body companyBody
	if err := decodeJSON(w, r, &body); err != nil {
		companyError(w, err)
		return
	}
	ownerID, _ := ownermw.OwnerID(r.Context())
	c, err := h.svc.Replace(r.Context(), ownerID, id, body.fields())
	if err != nil {
		companyError(w, err)
		return
	}
	httputil.WriteData(w, http.StatusOK, c)
}

func (h *CompanyHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id, ok := companyIDParam(w, r)
	if !ok {
		return
	}
	ownerID, _ := ownermw.OwnerID(r.Context())
	if err := h.svc.Delete(r.Context(), ownerID, id); err != nil {
		companyError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// SetLogo — тело и есть картинка (JPEG или PNG), как у фото контакта.
func (h *CompanyHandler) SetLogo(w http.ResponseWriter, r *http.Request) {
	id, ok := companyIDParam(w, r)
	if !ok {
		return
	}
	ownerID, _ := ownermw.OwnerID(r.Context())
	c, err := h.svc.SetLogo(r.Context(), ownerID, id, r.Body)
	if err != nil {
		companyError(w, err)
		return
	}
	httputil.WriteData(w, http.StatusOK, c)
}

func (h *CompanyHandler) DeleteLogo(w http.ResponseWriter, r *http.Request) {
	id, ok := companyIDParam(w, r)
	if !ok {
		return
	}
	ownerID, _ := ownermw.OwnerID(r.Context())
	if err := h.svc.DeleteLogo(r.Context(), ownerID, id); err != nil {
		companyError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// Logo — с вечным кешем: адрес у клиента содержит ?v=<logo_version>.
func (h *CompanyHandler) Logo(w http.ResponseWriter, r *http.Request) {
	id, ok := companyIDParam(w, r)
	if !ok {
		return
	}
	ownerID, _ := ownermw.OwnerID(r.Context())
	rc, contentType, c, err := h.svc.Logo(r.Context(), ownerID, id)
	if err != nil {
		companyError(w, err)
		return
	}
	defer rc.Close()
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
	w.Header().Set("ETag", strconv.Quote(strconv.FormatInt(c.LogoVersion, 10)))
	http.ServeContent(w, r, "", c.UpdatedAt, rc)
}

func (h *CompanyHandler) ListInteractions(w http.ResponseWriter, r *http.Request) {
	id, ok := companyIDParam(w, r)
	if !ok {
		return
	}
	params, err := paginationParams(r)
	if err != nil {
		companyError(w, err)
		return
	}
	ownerID, _ := ownermw.OwnerID(r.Context())
	result, err := h.svc.ListInteractions(r.Context(), ownerID, id, params)
	if err != nil {
		companyError(w, err)
		return
	}
	httputil.WritePagination(w, http.StatusOK, result.Items, &httputil.Pagination{
		Total: result.Total, Page: result.Page, Limit: result.Limit, TotalPages: result.TotalPages,
	}, nil)
}

func (h *CompanyHandler) AddInteraction(w http.ResponseWriter, r *http.Request) {
	id, ok := companyIDParam(w, r)
	if !ok {
		return
	}
	var body interactionBody
	if err := decodeJSON(w, r, &body); err != nil {
		companyError(w, err)
		return
	}
	ownerID, _ := ownermw.OwnerID(r.Context())
	i, err := h.svc.AddInteraction(r.Context(), ownerID, id, body.fields())
	if err != nil {
		companyError(w, err)
		return
	}
	httputil.WriteData(w, http.StatusCreated, i)
}

func (h *CompanyHandler) ReplaceInteraction(w http.ResponseWriter, r *http.Request) {
	id, ok := companyIDParam(w, r)
	if !ok {
		return
	}
	iid, ok := interactionIDParam(w, r)
	if !ok {
		return
	}
	var body interactionBody
	if err := decodeJSON(w, r, &body); err != nil {
		companyError(w, err)
		return
	}
	ownerID, _ := ownermw.OwnerID(r.Context())
	i, err := h.svc.ReplaceInteraction(r.Context(), ownerID, id, iid, body.fields())
	if err != nil {
		companyError(w, err)
		return
	}
	httputil.WriteData(w, http.StatusOK, i)
}

func (h *CompanyHandler) DeleteInteraction(w http.ResponseWriter, r *http.Request) {
	id, ok := companyIDParam(w, r)
	if !ok {
		return
	}
	iid, ok := interactionIDParam(w, r)
	if !ok {
		return
	}
	ownerID, _ := ownermw.OwnerID(r.Context())
	if err := h.svc.DeleteInteraction(r.Context(), ownerID, id, iid); err != nil {
		companyError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func companyIDParam(w http.ResponseWriter, r *http.Request) (company.CompanyID, bool) {
	id := chi.URLParam(r, "id")
	if err := requireUUID(id); err != nil {
		companyError(w, err)
		return "", false
	}
	return company.CompanyID(id), true
}

func interactionIDParam(w http.ResponseWriter, r *http.Request) (company.InteractionID, bool) {
	id := chi.URLParam(r, "interactionId")
	if err := validation.Var(id, "interaction_id", "uuid"); err != nil {
		companyError(w, err)
		return "", false
	}
	return company.InteractionID(id), true
}

func companyError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, company.ErrNotFound):
		writeNotFound(w, "Компания не найдена")
	case errors.Is(err, company.ErrNoLogo):
		writeNotFound(w, "У компании нет логотипа")
	case errors.Is(err, company.ErrInteraction):
		writeNotFound(w, "Запись журнала не найдена")
	case errors.Is(err, company.ErrNameTaken):
		httputil.WriteError(w, http.StatusConflict, httputil.CodeConflict, "Компания с таким названием уже есть")
	case errors.Is(err, service.ErrBadLogo):
		msg := strings.TrimPrefix(err.Error(), service.ErrBadLogo.Error()+": ")
		writeCommonError(w, validation.New("logo", "Логотип: "+msg))
	default:
		writeCommonError(w, err)
	}
}
