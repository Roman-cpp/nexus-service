package httputil

import (
	"encoding/json"
	"net/http"
)

type Response struct {
	Data any `json:"data"`
}

type PaginationResponse struct {
	Data       any         `json:"data"`
	Pagination *Pagination `json:"pagination"`
	// Counts агрегаты по всей коллекции, независимые от фильтра и страницы
	// (счетчики статусов у задач). Ресурсы без агрегатов поле не заполняют.
	Counts any `json:"counts,omitempty"`
}

type ErrorResponse struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// ErrorEnvelope конверт ошибки: { "error": { code, message, details } }.
// Именно его разбирает фронт (HttpErrorResponse в src/shared/model).
type ErrorEnvelope struct {
	Error APIError `json:"error"`
}

type APIError struct {
	Code    string        `json:"code"`
	Message string        `json:"message"`
	Details []ErrorDetail `json:"details,omitempty"`
}

// ErrorDetail описывает, какое именно поле не прошло проверку.
type ErrorDetail struct {
	Path    string `json:"path"`
	Message string `json:"message"`
}

// Коды ошибок в конверте. Клиент ориентируется на них, а не на текст сообщения.
const (
	CodeValidationError = "validation_error"
	CodeUnauthorized    = "unauthorized"
	CodeNotFound        = "not_found"
	CodePayloadTooLarge = "payload_too_large"
	CodeRateLimited     = "rate_limited"
	CodeInternalError   = "internal_error"
)

type Pagination struct {
	Total      int `json:"total"`
	Page       int `json:"page"`
	Limit      int `json:"limit"`
	TotalPages int `json:"total_pages"`
}

func WriteJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func WriteError(w http.ResponseWriter, status int, err error) {
	WriteJSON(w, status, ErrorResponse{
		Code:    http.StatusText(status),
		Message: err.Error(),
	})
}

// WriteAPIError отдает ошибку в конверте { "error": ... }.
func WriteAPIError(w http.ResponseWriter, status int, code, message string, details ...ErrorDetail) {
	WriteJSON(w, status, ErrorEnvelope{
		Error: APIError{Code: code, Message: message, Details: details},
	})
}
