package handler

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strconv"

	"nexus/pkg/httputil"
	"nexus/pkg/pagination"
	"nexus/pkg/validation"
)

const (
	defaultLimit = 50
	maxLimit     = 200

	// maxBodyBytes 100 000 символов кириллицы в UTF-8 — это до ~200 КБ,
	// остальное запас под экранирование JSON
	maxBodyBytes = 2 << 20
)

// errPayloadTooLarge тело запроса больше лимита боди-парсера
var errPayloadTooLarge = errors.New("payload too large")

// decodeJSON читает тело запроса, ограничивая его размер.
// Полностью пустое тело равносильно {}: у заметок это штатный сценарий —
// «+ Новая» создает пустую запись. Ресурсы с обязательными полями отсеют его
// на своей валидации.
func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)

	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		var tooLarge *http.MaxBytesError
		switch {
		case errors.As(err, &tooLarge):
			return errPayloadTooLarge
		case errors.Is(err, io.EOF):
			return nil
		}
		return validation.New("body", "Тело запроса не является корректным JSON")
	}
	return nil
}

// paginationParams разбирает page и limit строго: некорректное значение — это
// 400, а не тихий откат к значению по умолчанию.
func paginationParams(r *http.Request) (pagination.Params, error) {
	page, err := positiveIntQuery(r, "page", 1)
	if err != nil {
		return pagination.Params{}, err
	}

	limit, err := positiveIntQuery(r, "limit", defaultLimit)
	if err != nil {
		return pagination.Params{}, err
	}
	if limit > maxLimit {
		return pagination.Params{}, validation.New("limit", "Максимум "+strconv.Itoa(maxLimit))
	}

	return pagination.Params{Page: page, Limit: limit}, nil
}

func positiveIntQuery(r *http.Request, key string, def int) (int, error) {
	raw := r.URL.Query().Get(key)
	if raw == "" {
		return def, nil
	}

	v, err := strconv.Atoi(raw)
	if err != nil || v < 1 {
		return 0, validation.New(key, "Ожидается целое число больше нуля")
	}
	return v, nil
}

// requireUUID проверяет идентификатор из пути до похода в базу.
func requireUUID(id string) error {
	if !validation.IsUUID(id) {
		return validation.New("id", "Ожидается идентификатор в формате UUID")
	}
	return nil
}

// writeCommonError отдает ошибки, общие для всех ресурсов: валидация, слишком
// большое тело, все остальное — 500 без текста исключения наружу.
func writeCommonError(w http.ResponseWriter, err error) {
	var invalid *validation.Error
	switch {
	case errors.As(err, &invalid):
		httputil.WriteAPIError(w, http.StatusBadRequest,
			httputil.CodeValidationError, "Некорректные параметры запроса",
			httputil.ErrorDetail{Path: invalid.Path, Message: invalid.Message})
	case errors.Is(err, errPayloadTooLarge):
		httputil.WriteAPIError(w, http.StatusRequestEntityTooLarge,
			httputil.CodePayloadTooLarge, "Тело запроса слишком большое")
	default:
		log.Printf("internal error: %v", err)
		httputil.WriteAPIError(w, http.StatusInternalServerError,
			httputil.CodeInternalError, "Внутренняя ошибка сервиса")
	}
}

func writeNotFound(w http.ResponseWriter, message string) {
	httputil.WriteAPIError(w, http.StatusNotFound, httputil.CodeNotFound, message)
}
