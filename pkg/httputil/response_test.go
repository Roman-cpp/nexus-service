package httputil_test

import (
	"encoding/json"
	"net/http/httptest"
	"testing"

	"nexus/pkg/httputil"
)

func TestWriteDataEnvelope(t *testing.T) {
	w := httptest.NewRecorder()
	w.Header().Set(httputil.RequestIDHeader, "req-1")

	httputil.WriteData(w, 200, map[string]string{"id": "1"})

	var body struct {
		Data map[string]string `json:"data"`
		Meta struct {
			RequestID string `json:"request_id"`
			Timestamp string `json:"timestamp"`
		} `json:"meta"`
		Error json.RawMessage `json:"error"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("не удалось разобрать тело: %v", err)
	}

	if body.Data["id"] != "1" {
		t.Fatalf("data потерялась: %+v", body.Data)
	}
	if body.Meta.RequestID != "req-1" {
		t.Fatalf("meta.request_id не эхо заголовка: %q", body.Meta.RequestID)
	}
	if body.Meta.Timestamp == "" {
		t.Fatal("meta.timestamp пуст")
	}
	if body.Error != nil {
		t.Fatalf("у успешного ответа не должно быть ключа error, получено %s", body.Error)
	}
}

// у ошибки и успеха одна и та же meta — фронт достает request_id одним путем
// независимо от исхода запроса
func TestWriteErrorEnvelope(t *testing.T) {
	w := httptest.NewRecorder()
	w.Header().Set(httputil.RequestIDHeader, "req-2")

	httputil.WriteError(w, 404, httputil.CodeNotFound, "not found")

	var body struct {
		Data  json.RawMessage `json:"data"`
		Error struct {
			Code       string               `json:"code"`
			Message    string               `json:"message"`
			Violations []httputil.Violation `json:"violations"`
		} `json:"error"`
		Meta struct {
			RequestID string `json:"request_id"`
		} `json:"meta"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("не удалось разобрать тело: %v", err)
	}

	if body.Data != nil {
		t.Fatalf("у ответа с ошибкой не должно быть ключа data, получено %s", body.Data)
	}
	if body.Error.Code != httputil.CodeNotFound || body.Error.Message != "not found" {
		t.Fatalf("получено %+v", body.Error)
	}
	if body.Error.Violations != nil {
		t.Fatalf("WriteError не должен проставлять violations, получено %+v", body.Error.Violations)
	}
	if body.Meta.RequestID != "req-2" {
		t.Fatalf("meta.request_id не эхо заголовка: %q", body.Meta.RequestID)
	}
}

// поля формы уходят в violations, а не в открытый details — иначе клиенту
// пришлось бы гадать, в каком из двух ключей искать конкретное поле
func TestWriteValidationErrorViolations(t *testing.T) {
	w := httptest.NewRecorder()

	httputil.WriteValidationError(w, 400, httputil.CodeValidationError, "bad request", []httputil.Violation{
		{Field: "title", Message: "Поле обязательно"},
	})

	var body struct {
		Error struct {
			Violations []httputil.Violation `json:"violations"`
			Details    json.RawMessage      `json:"details"`
		} `json:"error"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("не удалось разобрать тело: %v", err)
	}

	if len(body.Error.Violations) != 1 || body.Error.Violations[0].Field != "title" {
		t.Fatalf("получено %+v", body.Error.Violations)
	}
	if body.Error.Details != nil {
		t.Fatalf("details должен остаться пустым, получено %s", body.Error.Details)
	}
}
