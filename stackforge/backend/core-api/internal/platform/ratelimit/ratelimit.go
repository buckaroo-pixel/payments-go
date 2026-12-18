// Package ratelimit — общий rate limiter поверх Redis (тот же инстанс, что
// уже используется под сессии/кэш/лидерборд — отдельный компонент вроде
// какого-нибудь API Gateway с лимитером заводить незачем).
package ratelimit

import (
	"context"
	"fmt"
	"log"
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

// incrScript — INCR и первичный EXPIRE атомарно одним скриптом. Раздельные
// INCR+EXPIRE могли бы оставить ключ без TTL навсегда, если процесс упадёт
// между двумя вызовами ровно на первом запросе окна.
var incrScript = redis.NewScript(`
local count = redis.call("INCR", KEYS[1])
if count == 1 then
	redis.call("EXPIRE", KEYS[1], ARGV[1])
end
return count
`)

// Limiter — фиксированное окно (fixed window): просто и достаточно для
// защиты от абьюза на масштабе MVP, точность на границах окна здесь не
// критична.
type Limiter struct {
	client *redis.Client
}

func NewLimiter(client *redis.Client) *Limiter {
	return &Limiter{client: client}
}

// Allow — true, если запрос с данным ключом укладывается в limit за window.
func (l *Limiter) Allow(ctx context.Context, key string, limit int, window time.Duration) (bool, error) {
	count, err := incrScript.Run(ctx, l.client, []string{key}, int(window.Seconds())).Int()
	if err != nil {
		return false, fmt.Errorf("rate limit %q: %w", key, err)
	}
	return count <= limit, nil
}

// KeyFunc строит ключ лимита из запроса (по IP, по пользователю и т.д.).
type KeyFunc func(*http.Request) string

// Middleware ограничивает частоту запросов по ключу из keyFunc. При
// недоступности Redis лимитер fail-open — не заваливать сервис из-за
// временной проблемы с Redis хуже, чем на время остаться без лимита.
func (l *Limiter) Middleware(name string, limit int, window time.Duration, keyFunc KeyFunc) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			key := "ratelimit:" + name + ":" + keyFunc(r)
			allowed, err := l.Allow(r.Context(), key, limit, window)
			if err != nil {
				log.Printf("rate limiter недоступен (%s): %v", name, err)
				next.ServeHTTP(w, r)
				return
			}
			if !allowed {
				w.Header().Set("Retry-After", strconv.Itoa(int(window.Seconds())))
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusTooManyRequests)
				w.Write([]byte(`{"error":"слишком много запросов, попробуйте позже"}`))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// ByIP — ключ по адресу клиента. Рассчитан на то, что перед core-api уже
// отработал chi/middleware.RealIP (разбирает X-Forwarded-For/X-Real-IP от
// доверенного внешнего nginx) — сам ratelimit ничьим заголовкам не верит.
func ByIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
