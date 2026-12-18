package emailverify

import (
	"errors"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

func newService(t *testing.T) (*Service, *miniredis.Miniredis) {
	t.Helper()
	srv := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: srv.Addr()})
	t.Cleanup(func() { _ = client.Close() })
	return NewService(client), srv
}

// Токен одноразовый: второе гашение — ErrInvalidOrExpired.
func TestIssueConsumeSingleUse(t *testing.T) {
	s, _ := newService(t)
	ctx := t.Context()

	token, err := s.Issue(ctx, 42)
	if err != nil {
		t.Fatal(err)
	}
	if len(token) != 64 {
		t.Fatalf("длина токена = %d, ожидали 64", len(token))
	}
	if id, err := s.Consume(ctx, token); err != nil || id != 42 {
		t.Fatalf("гашение: id=%d err=%v", id, err)
	}
	if _, err := s.Consume(ctx, token); !errors.Is(err, ErrInvalidOrExpired) {
		t.Fatalf("повторное гашение: err=%v", err)
	}
}

func TestConsumeExpired(t *testing.T) {
	s, srv := newService(t)
	ctx := t.Context()

	token, err := s.Issue(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	srv.FastForward(ttl + time.Second)
	if _, err := s.Consume(ctx, token); !errors.Is(err, ErrInvalidOrExpired) {
		t.Fatalf("истёкший токен: err=%v", err)
	}
}

func TestConsumeUnknown(t *testing.T) {
	s, _ := newService(t)
	if _, err := s.Consume(t.Context(), "nope"); !errors.Is(err, ErrInvalidOrExpired) {
		t.Fatalf("неизвестный токен: err=%v", err)
	}
}

// Недоступный Redis не маскируется под «ссылка устарела».
func TestConsumeRedisDown(t *testing.T) {
	s, srv := newService(t)
	srv.Close()
	_, err := s.Consume(t.Context(), "x")
	if err == nil || errors.Is(err, ErrInvalidOrExpired) {
		t.Fatalf("ожидали сетевую ошибку, получили %v", err)
	}
}
