package passwordreset

import (
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

// Issue()/Consume() с реально работающим Redis здесь не покрыты — нужен
// живой Redis, которого в этой песочнице нет (тот же случай, что и
// internal/ratelimit). Ниже — то, что проверяется без него: генерация
// токена и распространение ошибки при недоступном Redis.

// unreachableRedisClient — клиент на заведомо не слушающий порт: любой
// вызов вернёт сетевую ошибку быстро, без реального Redis.
func unreachableRedisClient() *redis.Client {
	return redis.NewClient(&redis.Options{
		Addr:        "127.0.0.1:1",
		DialTimeout: 200 * time.Millisecond,
	})
}

func TestRandomTokenIsHexAndUnique(t *testing.T) {
	a, err := randomToken()
	if err != nil {
		t.Fatalf("randomToken() вернул ошибку: %v", err)
	}
	b, err := randomToken()
	if err != nil {
		t.Fatalf("randomToken() вернул ошибку: %v", err)
	}
	if a == b {
		t.Error("два подряд вызова randomToken() вернули одинаковый токен")
	}
	if len(a) != 64 { // 32 байта в hex — 64 символа
		t.Errorf("длина токена = %d, ожидали 64", len(a))
	}
}

func TestIssuePropagatesErrorWhenRedisUnavailable(t *testing.T) {
	s := NewService(unreachableRedisClient())
	if _, err := s.Issue(t.Context(), 42); err == nil {
		t.Error("Issue() с недоступным Redis должен вернуть ошибку")
	}
}

func TestConsumePropagatesErrorWhenRedisUnavailable(t *testing.T) {
	s := NewService(unreachableRedisClient())
	_, err := s.Consume(t.Context(), "some-token")
	if err == nil {
		t.Error("Consume() с недоступным Redis должен вернуть ошибку")
	}
	if err == ErrInvalidOrExpired {
		t.Error("недоступность Redis не должна маскироваться под ErrInvalidOrExpired")
	}
}
