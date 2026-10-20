package handler

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"

	"nexus/internal/domain/calendar"
	"nexus/internal/domain/catalog"
	"nexus/internal/domain/event"
	"nexus/internal/domain/fileshare"
	ownermw "nexus/internal/middleware"
	"nexus/pkg/httputil"
	"nexus/pkg/validation"
)

type EventHandler struct {
	svc event.Service
}

func NewEventHandler(svc event.Service) *EventHandler {
	return &EventHandler{svc: svc}
}

// nullableString различает три состояния поля в PATCH: не передано (Set
// false), передано null (Set true, Value nil) и передано значение. Обычный
// указатель путает первые два, а у времени мероприятия null осмыслен: «на
// весь день».
type nullableString struct {
	Set   bool
	Value *string
}

func (n *nullableString) UnmarshalJSON(b []byte) error {
	// вызывается только для присутствующего ключа
	n.Set = true
	if bytes.Equal(b, []byte("null")) {
		n.Value = nil
		return nil
	}
	return json.Unmarshal(b, &n.Value)
}

// clearable переводит поле в форму UpdateDTO: nil — не менять, пустая
// строка — очистить.
func (n nullableString) clearable() *string {
	if !n.Set {
		return nil
	}
	if n.Value == nil {
		empty := ""
		return &empty
	}
	return n.Value
}

type eventCreateBody struct {
	Title     *string `json:"title"`
	StartsOn  *string `json:"starts_on"`
	EndsOn    *string `json:"ends_on"`
	StartTime *string `json:"start_time"`
	EndTime   *string `json:"end_time"`
	TimeZone  *string `json:"time_zone"`
	Place     *string `json:"place"`
	PlaceURL  *string `json:"place_url"`
	Note      *string `json:"note"`
	Status    *string `json:"status"`
	Reminders []int   `json:"reminders"`
}

type eventUpdateBody struct {
	Title     *string        `json:"title"`
	StartsOn  *string        `json:"starts_on"`
	EndsOn    *string        `json:"ends_on"`
	StartTime nullableString `json:"start_time"`
	EndTime   nullableString `json:"end_time"`
	TimeZone  *string        `json:"time_zone"`
	Place     *string        `json:"place"`
	PlaceURL  *string        `json:"place_url"`
	Note      *string        `json:"note"`
	Status    *string        `json:"status"`
	// nil — не менять; [] — убрать все напоминания
	Reminders *[]int `json:"reminders"`
}

// eventListItem — мероприятие в списке. Заметку репозиторий в списки не
// читает, и чтобы в ответе не было вводящего в заблуждение "note": "",
// поле перекрыто: encoding/json берет поле с меньшей глубиной вложенности,
// а nil с omitempty выпадает из JSON целиком.
type eventListItem struct {
	*event.Event
	Note *string `json:"note,omitempty"`
}

func (h *EventHandler) Create(w http.ResponseWriter, r *http.Request) {
	var body eventCreateBody
	if err := decodeJSON(w, r, &body); err != nil {
		eventError(w, err)
		return
	}

	ownerID, _ := ownermw.OwnerID(r.Context())
	e, err := h.svc.Create(r.Context(), ownerID, event.CreateDTO{
		Title:     deref(body.Title),
		StartsOn:  deref(body.StartsOn),
		EndsOn:    deref(body.EndsOn),
		StartTime: deref(body.StartTime),
		EndTime:   deref(body.EndTime),
		TimeZone:  deref(body.TimeZone),
		Place:     deref(body.Place),
		PlaceURL:  deref(body.PlaceURL),
		Note:      deref(body.Note),
		Status:    deref(body.Status),
		Reminders: body.Reminders,
	})
	if err != nil {
		eventError(w, err)
		return
	}

	httputil.WriteData(w, http.StatusCreated, e)
}

func (h *EventHandler) GetByID(w http.ResponseWriter, r *http.Request) {
	id, ok := eventIDParam(w, r)
	if !ok {
		return
	}

	ownerID, _ := ownermw.OwnerID(r.Context())
	d, err := h.svc.GetByID(r.Context(), ownerID, id)
	if err != nil {
		eventError(w, err)
		return
	}

	httputil.WriteData(w, http.StatusOK, d)
}

// List отдает мероприятия, пересекающие [from, to]. Обе границы
// необязательны: «Предстоящие» — from=сегодня, «Прошедшие» — to=вчера и
// order=desc, календарь — обе границы сетки месяца. «Сегодня» считает
// клиент: только он знает свой часовой пояс.
func (h *EventHandler) List(w http.ResponseWriter, r *http.Request) {
	params, err := paginationParams(r)
	if err != nil {
		eventError(w, err)
		return
	}

	q := r.URL.Query()
	var filter event.Filter
	if raw := q.Get("from"); raw != "" {
		d, err := calendar.ParseDate("from", raw)
		if err != nil {
			eventError(w, err)
			return
		}
		filter.From = &d
	}
	if raw := q.Get("to"); raw != "" {
		d, err := calendar.ParseDate("to", raw)
		if err != nil {
			eventError(w, err)
			return
		}
		filter.To = &d
	}
	if filter.From != nil && filter.To != nil && *filter.From > *filter.To {
		eventError(w, validation.New("to", "Конец диапазона раньше начала"))
		return
	}
	switch q.Get("order") {
	case "", "asc":
	case "desc":
		filter.Desc = true
	default:
		eventError(w, validation.New("order", "Допустимые значения: asc, desc"))
		return
	}

	ownerID, _ := ownermw.OwnerID(r.Context())
	result, err := h.svc.List(r.Context(), ownerID, filter, params)
	if err != nil {
		eventError(w, err)
		return
	}

	items := make([]eventListItem, 0, len(result.Items))
	for _, e := range result.Items {
		items = append(items, eventListItem{Event: e})
	}
	httputil.WritePagination(w, http.StatusOK, items, &httputil.Pagination{
		Total:      result.Total,
		Page:       result.Page,
		Limit:      result.Limit,
		TotalPages: result.TotalPages,
	}, nil)
}

func (h *EventHandler) Update(w http.ResponseWriter, r *http.Request) {
	id, ok := eventIDParam(w, r)
	if !ok {
		return
	}

	var body eventUpdateBody
	if err := decodeJSON(w, r, &body); err != nil {
		eventError(w, err)
		return
	}

	ownerID, _ := ownermw.OwnerID(r.Context())
	e, err := h.svc.Update(r.Context(), ownerID, id, event.UpdateDTO{
		Title:     body.Title,
		StartsOn:  body.StartsOn,
		EndsOn:    body.EndsOn,
		StartTime: body.StartTime.clearable(),
		EndTime:   body.EndTime.clearable(),
		TimeZone:  body.TimeZone,
		Place:     body.Place,
		PlaceURL:  body.PlaceURL,
		Note:      body.Note,
		Status:    body.Status,
		Reminders: body.Reminders,
	})
	if err != nil {
		eventError(w, err)
		return
	}

	httputil.WriteData(w, http.StatusOK, e)
}

// Delete удаляет мероприятие; ?delete_files=true — вместе с его папкой в
// «Диске». Файлы, прикрепленные из других папок, остаются в любом случае.
func (h *EventHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id, ok := eventIDParam(w, r)
	if !ok {
		return
	}

	var deleteFiles bool
	switch r.URL.Query().Get("delete_files") {
	case "", "false":
	case "true":
		deleteFiles = true
	default:
		eventError(w, validation.New("delete_files", "Допустимые значения: true, false"))
		return
	}

	ownerID, _ := ownermw.OwnerID(r.Context())
	if err := h.svc.Delete(r.Context(), ownerID, id, deleteFiles); err != nil {
		eventError(w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// UploadFile — multipart с полем file, как у загрузки в «Диск». Срок жизни
// и лимит скачиваний тут не задаются: это файл мероприятия, а не ссылка
// для раздачи.
func (h *EventHandler) UploadFile(w http.ResponseWriter, r *http.Request) {
	id, ok := eventIDParam(w, r)
	if !ok {
		return
	}

	if err := r.ParseMultipartForm(fileshare.MaxFileSize); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, httputil.CodeValidationError, "Ожидается multipart/form-data с полем file")
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, httputil.CodeValidationError, "Ожидается multipart/form-data с полем file")
		return
	}
	defer file.Close()

	ownerID, _ := ownermw.OwnerID(r.Context())
	f, err := h.svc.UploadFile(r.Context(), ownerID, id, &fileshare.UploadDTO{
		FileName:    header.Filename,
		ContentType: header.Header.Get("Content-Type"),
		Size:        header.Size,
		Reader:      file,
	})
	if err != nil {
		eventError(w, err)
		return
	}

	httputil.WriteData(w, http.StatusCreated, f)
}

// AttachFile прикрепляет файл, уже лежащий в «Диске». PUT: повтор с тем же
// файлом ничего не меняет.
func (h *EventHandler) AttachFile(w http.ResponseWriter, r *http.Request) {
	id, ok := eventIDParam(w, r)
	if !ok {
		return
	}
	fileID, ok := fileIDParam(w, r)
	if !ok {
		return
	}

	ownerID, _ := ownermw.OwnerID(r.Context())
	f, err := h.svc.AttachFile(r.Context(), ownerID, id, fileID)
	if err != nil {
		eventError(w, err)
		return
	}

	httputil.WriteData(w, http.StatusOK, f)
}

func (h *EventHandler) DetachFile(w http.ResponseWriter, r *http.Request) {
	id, ok := eventIDParam(w, r)
	if !ok {
		return
	}
	fileID, ok := fileIDParam(w, r)
	if !ok {
		return
	}

	ownerID, _ := ownermw.OwnerID(r.Context())
	if err := h.svc.DetachFile(r.Context(), ownerID, id, fileID); err != nil {
		eventError(w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func eventIDParam(w http.ResponseWriter, r *http.Request) (event.EventID, bool) {
	id := chi.URLParam(r, "id")
	if err := requireUUID(id); err != nil {
		eventError(w, err)
		return "", false
	}
	return event.EventID(id), true
}

func fileIDParam(w http.ResponseWriter, r *http.Request) (fileshare.FileShareID, bool) {
	id := chi.URLParam(r, "fileId")
	if err := validation.Var(id, "file_id", "uuid"); err != nil {
		eventError(w, err)
		return "", false
	}
	return fileshare.FileShareID(id), true
}

func eventError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, event.ErrNotFound):
		writeNotFound(w, "Мероприятие не найдено")
	case errors.Is(err, event.ErrEmptyUpdate):
		httputil.WriteError(w, http.StatusBadRequest, httputil.CodeValidationError,
			"Нужно передать хотя бы одно поле")
	case errors.Is(err, fileshare.ErrNotFound):
		writeNotFound(w, "Файл не найден")
	// ошибки загрузки — те же, что у «Диска»: размер, пустое имя и т.п.
	case errors.Is(err, fileshare.ErrFileTooLarge),
		errors.Is(err, fileshare.ErrEmptyFile),
		errors.Is(err, fileshare.ErrInvalidFileName),
		errors.Is(err, catalog.ErrNotFound):
		fileshareError(w, err)
	default:
		writeCommonError(w, err)
	}
}
