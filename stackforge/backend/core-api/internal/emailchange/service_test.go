package emailchange

import (
	"errors"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

func newService(t *testing.T) *Service {
	t.Helper()
	srv := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: srv.Addr()})
	t.Cleanup(func() { _ = client.Close() })
	return NewService(client)
}

// Токен одноразовый и несёт id пользователя и новый адрес.
func TestIssueConsume(t *testing.T) {
	s := newService(t)
	ctx := t.Context()
	token, err := s.Issue(ctx, 7, "new@x.test")
	if err != nil {
		t.Fatal(err)
	}
	uid, email, err := s.Consume(ctx, token)
	if err != nil || uid != 7 || email != "new@x.test" {
		t.Fatalf("uid=%d email=%q err=%v", uid, email, err)
	}
	if _, _, err := s.Consume(ctx, token); !errors.Is(err, ErrInvalidOrExpired) {
		t.Fatalf("повторное использование: err=%v", err)
	}
	if _, ok, _ := s.Pending(ctx, 7); ok {
		t.Fatal("после подтверждения ожидающей смены быть не должно")
	}
}

// Новый запрос гасит предыдущий; ожидающий адрес — последний.
func TestIssueReplacesPrevious(t *testing.T) {
	s := newService(t)
	ctx := t.Context()
	first, _ := s.Issue(ctx, 7, "a@x.test")
	second, _ := s.Issue(ctx, 7, "b@x.test")
	if _, _, err := s.Consume(ctx, first); !errors.Is(err, ErrInvalidOrExpired) {
		t.Fatalf("прежняя ссылка должна не работать: err=%v", err)
	}
	if email, ok, err := s.Pending(ctx, 7); err != nil || !ok || email != "b@x.test" {
		t.Fatalf("pending: %q %v %v", email, ok, err)
	}
	if _, email, err := s.Consume(ctx, second); err != nil || email != "b@x.test" {
		t.Fatalf("вторая ссылка: %q %v", email, err)
	}
}

// Отмена гасит ссылку.
func TestCancel(t *testing.T) {
	s := newService(t)
	ctx := t.Context()
	token, _ := s.Issue(ctx, 7, "a@x.test")
	if err := s.Cancel(ctx, 7); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Consume(ctx, token); !errors.Is(err, ErrInvalidOrExpired) {
		t.Fatalf("после отмены ссылка должна не работать: err=%v", err)
	}
	if err := s.Cancel(ctx, 7); err != nil {
		t.Fatalf("повторная отмена: %v", err)
	}
}
