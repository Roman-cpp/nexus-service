package httputil

import (
	"encoding/json"
	"net/http"
	"time"
)

// RequestIDHeader — сквозной идентификатор запроса. Гейтвей проставляет его
// на входе (proxy_set_header X-Request-Id $request_id в nginx), middleware
// RequestID (internal/middleware) читает его и кладет тем же именем в ответ —
// значение из заголовка и из meta.request_id всегда совпадает.
const RequestIDHeader = "X-Request-Id"

// Meta общая часть успеха и ошибки: request_id для тикета в поддержку
// достается одним и тем же путем независимо от исхода запроса, timestamp —
// момент ответа, RFC3339 UTC.
type Meta struct {
	RequestID string `json:"request_id,omitempty"`
	Timestamp string `json:"timestamp"`
}

func newMeta(w http.ResponseWriter) Meta {
	return Meta{
		RequestID: w.Header().Get(RequestIDHeader),
		Timestamp: time.Now().UTC().Format(time.RFC3339),
	}
}

// Response тело успешного ответа с одиночным объектом или произвольной
// коллекцией без пагинации.
type Response struct {
	Data any  `json:"data"`
	Meta Meta `json:"meta"`
}

// PaginationResponse тело успешного ответа со списком.
type PaginationResponse struct {
	Data       any         `json:"data"`
	Pagination *Pagination `json:"pagination"`
	// Counts агрегаты по всей коллекции, независимые от фильтра и страницы
	// (счетчики статусов у задач). Ресурсы без агрегатов поле не заполняют.
	Counts any  `json:"counts,omitempty"`
	Meta   Meta `json:"meta"`
}

type Pagination struct {
	Total      int `json:"total"`
	Page       int `json:"page"`
	Limit      int `json:"limit"`
	TotalPages int `json:"total_pages"`
}

// ErrorResponse единственный формат тела ошибки: { "error": {...}, "meta": {...} }.
type ErrorResponse struct {
	Error APIError `json:"error"`
	Meta  Meta     `json:"meta"`
}

type APIError struct {
	// Code стабильный SCREAMING_SNAKE-код — единственное поле, по которому
	// клиенту разрешено ветвиться. Message — текст для показа/лога, набор
	// его значений не стабилен.
	Code    string `json:"code"`
	Message string `json:"message"`
	// Details открытый объект атрибутов ошибки, не привязанных к полю формы
	// (код и текст апстрима и т.п.). У доменных ошибок сервиса сейчас нет
	// такого контекста, поле — задел под будущий его источник.
	Details any `json:"details,omitempty"`
	// Violations — нарушения формы запроса, только при CodeValidationError.
	// Отдельно от Details: клиент подсвечивает поля формы по этому списку и
	// не должен угадывать, лежат ли они в открытом Details.
	Violations []Violation `json:"violations,omitempty"`
}

// Violation одно нарушенное поле запроса.
type Violation struct {
	// Field путь до поля через точку, в именах запроса (snake_case), без
	// ведущей точки; пустая строка — межполевая ошибка.
	Field   string `json:"field"`
	Message string `json:"message"`
}

// Коды ошибок в конверте. Клиент ориентируется на них, а не на текст сообщения.
const (
	CodeValidationError      = "VALIDATION_ERROR"
	CodeUnauthorized         = "UNAUTHORIZED"
	CodeForbidden            = "FORBIDDEN"
	CodeNotFound             = "NOT_FOUND"
	CodeConflict             = "CONFLICT"
	CodeGone                 = "GONE"
	CodePayloadTooLarge      = "PAYLOAD_TOO_LARGE"
	CodeUnsupportedMediaType = "UNSUPPORTED_MEDIA_TYPE"
	CodeRateLimited          = "RATE_LIMITED"
	// CodePushDisabled — у сервиса не заданы VAPID-ключи, push выключен.
	CodePushDisabled = "PUSH_DISABLED"
	// CodeVersionConflict — запись изменили после того, как клиент ее
	// прочитал; клиент перечитывает ее, а не повторяет запрос как есть.
	CodeVersionConflict = "VERSION_CONFLICT"
	// CodeHasChildren — удаление записи с вложенными без явного согласия.
	CodeHasChildren = "HAS_CHILDREN"
	// CodeQuotaExceeded — файл не помещается в место, отведенное
	// пользователю; повтор не поможет, пока он что-то не удалит.
	CodeQuotaExceeded = "QUOTA_EXCEEDED"
	CodeInternalError = "INTERNAL_ERROR"
)

func WriteJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

// WriteData отдает успешный ответ с одиночным объектом или коллекцией целиком.
func WriteData(w http.ResponseWriter, status int, data any) {
	WriteJSON(w, status, Response{Data: data, Meta: newMeta(w)})
}

// WritePagination отдает список с пагинацией. counts — nil, если у ресурса
// нет агрегатов по коллекции.
func WritePagination(w http.ResponseWriter, status int, data any, p *Pagination, counts any) {
	WriteJSON(w, status, PaginationResponse{Data: data, Pagination: p, Counts: counts, Meta: newMeta(w)})
}

// WriteError отдает ошибку в едином конверте. code — одна из констант выше.
func WriteError(w http.ResponseWriter, status int, code, message string) {
	WriteJSON(w, status, ErrorResponse{
		Error: APIError{Code: code, Message: message},
		Meta:  newMeta(w),
	})
}

// WriteValidationError — ошибка формы: непрошедшие поля идут в violations.
func WriteValidationError(w http.ResponseWriter, status int, code, message string, violations []Violation) {
	WriteJSON(w, status, ErrorResponse{
		Error: APIError{Code: code, Message: message, Violations: violations},
		Meta:  newMeta(w),
	})
}
