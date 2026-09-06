package middleware

import (
	"math"
	"net/http"
	"strconv"
	"sync"
	"time"

	"nexus/pkg/httputil"
)

// sweepInterval периодичность уборки ведер: без нее map растет по числу
// пользователей, побывавших в процессе с момента старта.
const sweepInterval = 5 * time.Minute

// RateLimitByOwner ограничивает модифицирующие запросы одного пользователя.
// Лимит задан ведром на всю минуту, а не равномерным потоком: переключение
// статусов кликами по списку и автосейв при наборе текста дают короткие всплески,
// которые не должны ловить 429.
// Чтение не ограничивается — оно дешевое и идет пачками при листании.
func RateLimitByOwner(perMinute int) func(http.Handler) http.Handler {
	limiter := newOwnerLimiter(perMinute)

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !isModifying(r.Method) {
				next.ServeHTTP(w, r)
				return
			}

			ownerID, _ := OwnerID(r.Context())
			if !limiter.allow(ownerID) {
				// обязателен для 429 (см. response-format.md, §5): ведро
				// восстанавливает токен не быстрее, чем за retryAfter секунд
				w.Header().Set("Retry-After", strconv.Itoa(limiter.retryAfter))
				httputil.WriteError(w, http.StatusTooManyRequests,
					httputil.CodeRateLimited, "Слишком много запросов, попробуйте позже")
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

func isModifying(method string) bool {
	switch method {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return true
	default:
		return false
	}
}

type ownerBucket struct {
	tokens   float64
	lastSeen time.Time
}

type ownerLimiter struct {
	mu        sync.Mutex
	buckets   map[string]*ownerBucket
	burst     float64 // размер ведра — весь минутный лимит
	refill    float64 // токенов в секунду
	lastSweep time.Time
	// retryAfter секунд до восстановления одного токена — значение
	// заголовка Retry-After на 429, округленное вверх: раньше этого срока
	// повтор гарантированно снова получит отказ.
	retryAfter int
}

func newOwnerLimiter(perMinute int) *ownerLimiter {
	refill := float64(perMinute) / 60
	return &ownerLimiter{
		buckets:    make(map[string]*ownerBucket),
		burst:      float64(perMinute),
		refill:     refill,
		lastSweep:  time.Now(),
		retryAfter: int(math.Ceil(1 / refill)),
	}
}

func (l *ownerLimiter) allow(ownerID string) bool {
	now := time.Now()

	l.mu.Lock()
	defer l.mu.Unlock()

	l.sweep(now)

	b, ok := l.buckets[ownerID]
	if !ok {
		b = &ownerBucket{tokens: l.burst}
		l.buckets[ownerID] = b
	} else {
		b.tokens = math.Min(l.burst, b.tokens+now.Sub(b.lastSeen).Seconds()*l.refill)
	}
	b.lastSeen = now

	if b.tokens < 1 {
		return false
	}
	b.tokens--
	return true
}

// sweep выбрасывает ведра, которые к этому моменту успели восстановиться
// целиком: они неотличимы от заново созданных.
func (l *ownerLimiter) sweep(now time.Time) {
	if now.Sub(l.lastSweep) < sweepInterval {
		return
	}
	l.lastSweep = now

	for ownerID, b := range l.buckets {
		if now.Sub(b.lastSeen).Seconds()*l.refill >= l.burst {
			delete(l.buckets, ownerID)
		}
	}
}
