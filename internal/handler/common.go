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
	// правила валидатора собираются строкой, поэтому предел берется из
	// константы, а не дублируется литералом
	if err := validation.Var(limit, "limit", "lte="+strconv.Itoa(maxLimit)); err != nil {
		return pagination.Params{}, err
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
	return validation.Var(id, "id", "uuid")
}

// writeCommonError отдает ошибки, общие для всех ресурсов: валидация, слишком
// большое тело, все остальное — 500 без текста исключения наружу.
func writeCommonError(w http.ResponseWriter, err error) {
	var invalid validation.Errors
	switch {
	case errors.As(err, &invalid):
		httputil.WriteValidationError(w, http.StatusBadRequest,
			httputil.CodeValidationError, "Некорректные параметры запроса",
			toViolations(invalid))
	case errors.Is(err, errPayloadTooLarge):
		httputil.WriteError(w, http.StatusRequestEntityTooLarge,
			httputil.CodePayloadTooLarge, "Тело запроса слишком большое")
	default:
		log.Printf("internal error: %v", err)
		httputil.WriteError(w, http.StatusInternalServerError,
			httputil.CodeInternalError, "Внутренняя ошибка сервиса")
	}
}

// toViolations разворачивает ошибку валидации в violations ответа: клиент
// подсвечивает поля по field, поэтому в ответ уходят все непрошедшие сразу.
func toViolations(invalid validation.Errors) []httputil.Violation {
	violations := make([]httputil.Violation, 0, len(invalid))
	for _, field := range invalid {
		violations = append(violations, httputil.Violation{Field: field.Path, Message: field.Message})
	}
	return violations
}

func writeNotFound(w http.ResponseWriter, message string) {
	httputil.WriteError(w, http.StatusNotFound, httputil.CodeNotFound, message)
}
