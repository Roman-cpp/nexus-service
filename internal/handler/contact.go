package handler

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"nexus/internal/domain/calendar"
	"nexus/internal/domain/contact"
	ownermw "nexus/internal/middleware"
	"nexus/internal/service"
	"nexus/pkg/httputil"
	"nexus/pkg/validation"
)

type ContactHandler struct {
	svc *service.ContactService
}

func NewContactHandler(svc *service.ContactService) *ContactHandler {
	return &ContactHandler{svc: svc}
}

// contactBody — форма контакта целиком: и для создания, и для замены.
type contactBody struct {
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name"`
	// company_id — выбрана из справочника; company — вписана названием
	// (найдется или заведется). Если есть оба, решает company_id.
	CompanyID          *string             `json:"company_id"`
	Company            string              `json:"company"`
	Position           string              `json:"position"`
	Phones             []contact.Channel   `json:"phones"`
	Emails             []contact.Channel   `json:"emails"`
	Messengers         []contact.Messenger `json:"messengers"`
	Addresses          []contact.Channel   `json:"addresses"`
	Tags               []string            `json:"tags"`
	Note               string              `json:"note"`
	Favorite           bool                `json:"favorite"`
	Birthday           *string             `json:"birthday"`
	BirthdayRemindDays *int                `json:"birthday_remind_days"`
	TimeZone           string              `json:"time_zone"`
}

func (b contactBody) fields() contact.Fields {
	return contact.Fields{
		FirstName: b.FirstName, LastName: b.LastName,
		CompanyID: b.CompanyID, Company: b.Company, Position: b.Position,
		Phones: b.Phones, Emails: b.Emails, Messengers: b.Messengers, Addresses: b.Addresses,
		Tags: b.Tags, Note: b.Note, Favorite: b.Favorite,
		Birthday: b.Birthday, BirthdayRemindDays: b.BirthdayRemindDays, TimeZone: b.TimeZone,
	}
}

func (h *ContactHandler) Create(w http.ResponseWriter, r *http.Request) {
	var body contactBody
	if err := decodeJSON(w, r, &body); err != nil {
		contactError(w, err)
		return
	}
	ownerID, _ := ownermw.OwnerID(r.Context())
	c, err := h.svc.Create(r.Context(), ownerID, body.fields())
	if err != nil {
		contactError(w, err)
		return
	}
	httputil.WriteData(w, http.StatusCreated, c)
}

func (h *ContactHandler) GetByID(w http.ResponseWriter, r *http.Request) {
	id, ok := contactIDParam(w, r)
	if !ok {
		return
	}
	ownerID, _ := ownermw.OwnerID(r.Context())
	c, err := h.svc.GetByID(r.Context(), ownerID, id)
	if err != nil {
		contactError(w, err)
		return
	}
	httputil.WriteData(w, http.StatusOK, c)
}

// List — по алфавиту. q — поиск, tag — фильтр по тегу, favorite=true —
// только избранные.
func (h *ContactHandler) List(w http.ResponseWriter, r *http.Request) {
	params, err := paginationParams(r)
	if err != nil {
		contactError(w, err)
		return
	}
	q := r.URL.Query()
	filter := contact.Filter{
		Query:    strings.TrimSpace(q.Get("q")),
		Tag:      strings.TrimSpace(q.Get("tag")),
		Favorite: q.Get("favorite") == "true",
	}

	ownerID, _ := ownermw.OwnerID(r.Context())
	result, err := h.svc.List(r.Context(), ownerID, filter, params)
	if err != nil {
		contactError(w, err)
		return
	}
	httputil.WritePagination(w, http.StatusOK, result.Items, &httputil.Pagination{
		Total:      result.Total,
		Page:       result.Page,
		Limit:      result.Limit,
		TotalPages: result.TotalPages,
	}, nil)
}

func (h *ContactHandler) Replace(w http.ResponseWriter, r *http.Request) {
	id, ok := contactIDParam(w, r)
	if !ok {
		return
	}
	var body contactBody
	if err := decodeJSON(w, r, &body); err != nil {
		contactError(w, err)
		return
	}
	ownerID, _ := ownermw.OwnerID(r.Context())
	c, err := h.svc.Replace(r.Context(), ownerID, id, body.fields())
	if err != nil {
		contactError(w, err)
		return
	}
	httputil.WriteData(w, http.StatusOK, c)
}

func (h *ContactHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id, ok := contactIDParam(w, r)
	if !ok {
		return
	}
	ownerID, _ := ownermw.OwnerID(r.Context())
	if err := h.svc.Delete(r.Context(), ownerID, id); err != nil {
		contactError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *ContactHandler) Tags(w http.ResponseWriter, r *http.Request) {
	ownerID, _ := ownermw.OwnerID(r.Context())
	tags, err := h.svc.ListTags(r.Context(), ownerID)
	if err != nil {
		contactError(w, err)
		return
	}
	httputil.WriteData(w, http.StatusOK, tags)
}

// Birthdays — дни рождения в диапазоне календаря [from, to], до 366 дней.
func (h *ContactHandler) Birthdays(w http.ResponseWriter, r *http.Request) {
	rng, err := calendar.ParseRange(r.URL.Query().Get("from"), r.URL.Query().Get("to"))
	if err != nil {
		contactError(w, err)
		return
	}
	ownerID, _ := ownermw.OwnerID(r.Context())
	out, err := h.svc.Birthdays(r.Context(), ownerID, rng.From.Time(), rng.To.Time())
	if err != nil {
		contactError(w, err)
		return
	}
	httputil.WriteData(w, http.StatusOK, out)
}

// SetPhoto — тело запроса и есть картинка (JPEG или PNG), без multipart:
// клиент сам ужимает фото и шлет готовые байты.
func (h *ContactHandler) SetPhoto(w http.ResponseWriter, r *http.Request) {
	id, ok := contactIDParam(w, r)
	if !ok {
		return
	}
	ownerID, _ := ownermw.OwnerID(r.Context())
	c, err := h.svc.SetPhoto(r.Context(), ownerID, id, r.Body)
	if err != nil {
		contactError(w, err)
		return
	}
	httputil.WriteData(w, http.StatusOK, c)
}

func (h *ContactHandler) DeletePhoto(w http.ResponseWriter, r *http.Request) {
	id, ok := contactIDParam(w, r)
	if !ok {
		return
	}
	ownerID, _ := ownermw.OwnerID(r.Context())
	if err := h.svc.DeletePhoto(r.Context(), ownerID, id); err != nil {
		contactError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// Photo отдает фото. Адрес у клиента содержит ?v=<photo_version>, новое фото
// — новый адрес, поэтому кеш долгий и неизменяемый.
func (h *ContactHandler) Photo(w http.ResponseWriter, r *http.Request) {
	id, ok := contactIDParam(w, r)
	if !ok {
		return
	}
	ownerID, _ := ownermw.OwnerID(r.Context())
	rc, contentType, c, err := h.svc.Photo(r.Context(), ownerID, id)
	if err != nil {
		contactError(w, err)
		return
	}
	defer rc.Close()

	w.Header().Set("Content-Type", contentType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
	w.Header().Set("ETag", strconv.Quote(strconv.FormatInt(c.PhotoVersion, 10)))
	http.ServeContent(w, r, "", c.UpdatedAt, rc)
}

// maxImportBytes — файл книги с фото: сотни контактов по ~100 КБ фото.
// Больше — это уже не книга, а ошибка; у шлюза предел 100 МБ.
const maxImportBytes = 50 << 20

// Export отдает всю книгу файлом vCard.
func (h *ContactHandler) Export(w http.ResponseWriter, r *http.Request) {
	ownerID, _ := ownermw.OwnerID(r.Context())
	data, err := h.svc.Export(r.Context(), ownerID)
	if err != nil {
		contactError(w, err)
		return
	}
	name := "contacts-" + time.Now().UTC().Format("2006-01-02") + ".vcf"
	w.Header().Set("Content-Type", "text/vcard; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = w.Write(data)
}

// Import заменяет книгу содержимым файла vCard: тело запроса — сам файл,
// без multipart, как у фото. time_zone — пояс напоминаний для карточек из
// чужих программ, обычно пояс браузера.
func (h *ContactHandler) Import(w http.ResponseWriter, r *http.Request) {
	ownerID, _ := ownermw.OwnerID(r.Context())
	body := http.MaxBytesReader(w, r.Body, maxImportBytes)
	stats, err := h.svc.Import(r.Context(), ownerID, body, r.URL.Query().Get("time_zone"))
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		writeCommonError(w, validation.New("file", "Файл больше 50 МБ"))
		return
	}
	if err != nil {
		contactError(w, err)
		return
	}
	httputil.WriteData(w, http.StatusOK, stats)
}

func contactIDParam(w http.ResponseWriter, r *http.Request) (contact.ContactID, bool) {
	id := chi.URLParam(r, "id")
	if err := requireUUID(id); err != nil {
		contactError(w, err)
		return "", false
	}
	return contact.ContactID(id), true
}

func contactError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, contact.ErrNotFound):
		writeNotFound(w, "Контакт не найден")
	case errors.Is(err, contact.ErrNoPhoto):
		writeNotFound(w, "У контакта нет фото")
	case errors.Is(err, contact.ErrBadPhoto):
		// текст ошибки уже про то, что не так: размер, формат, стороны
		msg := strings.TrimPrefix(err.Error(), contact.ErrBadPhoto.Error()+": ")
		writeCommonError(w, validation.New("photo", "Фото: "+msg))
	default:
		writeCommonError(w, err)
	}
}
