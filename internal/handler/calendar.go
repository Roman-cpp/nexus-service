package handler

import (
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"

	"nexus/internal/domain/calendar"
	ownermw "nexus/internal/middleware"
	"nexus/pkg/httputil"
)

type CalendarHandler struct {
	svc calendar.Service
}

func NewCalendarHandler(svc calendar.Service) *CalendarHandler {
	return &CalendarHandler{svc: svc}
}

// List отдает замечания за диапазон дат. Фронт запрашивает сетку месяца целиком
// (42 дня), поэтому в ответ попадают и дни соседних месяцев.
func (h *CalendarHandler) List(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	rng, err := calendar.ParseRange(query.Get("from"), query.Get("to"))
	if err != nil {
		calendarError(w, err)
		return
	}

	ownerID, _ := ownermw.OwnerID(r.Context())
	notes, err := h.svc.ListByRange(r.Context(), ownerID, rng)
	if err != nil {
		calendarError(w, err)
		return
	}

	httputil.WriteJSON(w, http.StatusOK, httputil.Response{Data: notes})
}

func (h *CalendarHandler) GetByDate(w http.ResponseWriter, r *http.Request) {
	date, err := calendar.ParseDate("date", chi.URLParam(r, "date"))
	if err != nil {
		calendarError(w, err)
		return
	}

	ownerID, _ := ownermw.OwnerID(r.Context())
	n, err := h.svc.GetByDate(r.Context(), ownerID, date)
	if err != nil {
		calendarError(w, err)
		return
	}

	httputil.WriteJSON(w, http.StatusOK, httputil.Response{Data: n})
}

// Upsert сохраняет замечание дня: 200 и при создании, и при обновлении.
func (h *CalendarHandler) Upsert(w http.ResponseWriter, r *http.Request) {
	date, err := calendar.ParseDate("date", chi.URLParam(r, "date"))
	if err != nil {
		calendarError(w, err)
		return
	}

	// date берется только из пути; одноименное поле в теле игнорируется
	var body struct {
		Text string `json:"text"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		calendarError(w, err)
		return
	}

	ownerID, _ := ownermw.OwnerID(r.Context())
	n, err := h.svc.Upsert(r.Context(), ownerID, date, calendar.UpsertDTO{Text: body.Text})
	if err != nil {
		calendarError(w, err)
		return
	}

	httputil.WriteJSON(w, http.StatusOK, httputil.Response{Data: n})
}

func (h *CalendarHandler) Delete(w http.ResponseWriter, r *http.Request) {
	date, err := calendar.ParseDate("date", chi.URLParam(r, "date"))
	if err != nil {
		calendarError(w, err)
		return
	}

	ownerID, _ := ownermw.OwnerID(r.Context())
	if err := h.svc.Delete(r.Context(), ownerID, date); err != nil {
		calendarError(w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func calendarError(w http.ResponseWriter, err error) {
	if errors.Is(err, calendar.ErrNotFound) {
		writeNotFound(w, "Замечание не найдено")
		return
	}
	writeCommonError(w, err)
}
