package middleware

import (
	"context"
	"net/http"

	"nexus/pkg/httputil"
)

type contextKey string

const contextKeyOwnerID contextKey = "owner_id"

// RequireOwner требует заголовок X-User-Id, выставленный gateway после auth_request
// к auth-service, и кладет его в контекст как ID владельца запрашиваемых ресурсов.
func RequireOwner(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ownerID := r.Header.Get("X-User-Id")
		if ownerID == "" {
			// строго 401: на нем фронтовый интерцептор делает POST /auth/refresh
			// и повторяет запрос; на 403 автопродление сессии не сработает
			httputil.WriteAPIError(w, http.StatusUnauthorized,
				httputil.CodeUnauthorized, "Требуется авторизация")
			return
		}
		ctx := context.WithValue(r.Context(), contextKeyOwnerID, ownerID)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// OwnerID возвращает ID владельца, положенный в контекст middleware'ом RequireOwner.
func OwnerID(ctx context.Context) (string, bool) {
	v, ok := ctx.Value(contextKeyOwnerID).(string)
	return v, ok
}
