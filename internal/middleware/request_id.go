package middleware

import (
	"crypto/rand"
	"fmt"
	"net/http"

	"nexus/pkg/httputil"
)

// RequestID переносит сквозной идентификатор запроса из входящего заголовка
// в ответ: гейтвей проставляет X-Request-Id на входе ($request_id в nginx),
// сервису остается лишь вернуть то же значение — по нему связываются лог
// гейтвея, лог сервиса и meta.request_id тела ответа.
//
// Свой генератор — на случай прямого обращения к сервису мимо гейтвея
// (локальная отладка, health-чек): без него meta.request_id был бы пуст.
func RequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get(httputil.RequestIDHeader)
		if id == "" {
			id = newRequestID()
		}
		w.Header().Set(httputil.RequestIDHeader, id)
		next.ServeHTTP(w, r)
	})
}

func newRequestID() string {
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	return fmt.Sprintf("%x", b)
}
