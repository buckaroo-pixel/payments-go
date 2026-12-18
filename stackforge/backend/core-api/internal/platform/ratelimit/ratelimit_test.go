package ratelimit

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

// Allow()/Middleware() с реально считающим Redis не покрыты здесь — нужен
// живой Redis, которого в этой песочнице нет. Ниже — то, что проверяется
// без него: чистая ByIP и задокументированное fail-open поведение
// (недоступный Redis не должен ронять сервис, см. Middleware).

func TestByIPSplitsHostPort(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.RemoteAddr = "203.0.113.7:54321"

	if got := ByIP(r); got != "203.0.113.7" {
		t.Errorf("ByIP() = %q, ожидали %q", got, "203.0.113.7")
	}
}

func TestByIPFallsBackToRawRemoteAddr(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	// Без порта — net.SplitHostPort вернёт ошибку, ByIP должен вернуть как
	// есть, а не запаниковать/обрезать строку.
	r.RemoteAddr = "malformed-address"

	if got := ByIP(r); got != "malformed-address" {
		t.Errorf("ByIP() = %q, ожидали %q как есть", got, "malformed-address")
	}
}

// unreachableRedisClient — клиент на заведомо не слушающий порт: любой
// вызов вернёт сетевую ошибку быстро, без реального Redis.
func unreachableRedisClient() *redis.Client {
	return redis.NewClient(&redis.Options{
		Addr:        "127.0.0.1:1",
		DialTimeout: 200 * time.Millisecond,
	})
}

func TestMiddlewareFailsOpenWhenRedisUnavailable(t *testing.T) {
	limiter := NewLimiter(unreachableRedisClient())
	called := false
	handler := limiter.Middleware("test", 1, time.Minute, ByIP)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "203.0.113.7:1"
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if !called {
		t.Error("при недоступном Redis handler должен всё равно вызываться (fail-open)")
	}
	if rec.Code != http.StatusOK {
		t.Errorf("код ответа = %d, ожидали 200 (fail-open не должен блокировать запрос)", rec.Code)
	}
}

func TestAllowReturnsErrorWhenRedisUnavailable(t *testing.T) {
	limiter := NewLimiter(unreachableRedisClient())
	_, err := limiter.Allow(t.Context(), "key", 10, time.Minute)
	if err == nil {
		t.Error("Allow() с недоступным Redis должен вернуть ошибку — её обрабатывает вызывающий (см. Middleware)")
	}
}
