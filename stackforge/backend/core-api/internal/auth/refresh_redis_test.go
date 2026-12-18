package auth

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

func miniredisService(t *testing.T) (*Service, *miniredis.Miniredis) {
	t.Helper()
	srv := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: srv.Addr()})
	t.Cleanup(func() { _ = client.Close() })
	return NewService("test-secret", client), srv
}

// Неизвестный токен — отказ.
func TestRotateRefreshTokenUnknown(t *testing.T) {
	s, _ := miniredisService(t)
	if _, _, err := s.RotateRefreshToken(t.Context(), "nope"); !errors.Is(err, ErrInvalidRefreshToken) {
		t.Fatalf("err=%v, ожидали ErrInvalidRefreshToken", err)
	}
}

// Отзыв всех токенов пользователя не трогает чужие; выпущенный после отзыва
// токен работает.
func TestRevokeUserRefreshTokens(t *testing.T) {
	s, _ := miniredisService(t)
	ctx := t.Context()

	a, _ := s.IssueRefreshToken(ctx, 7)
	b, _ := s.IssueRefreshToken(ctx, 7)
	other, _ := s.IssueRefreshToken(ctx, 8)

	if err := s.RevokeUserRefreshTokens(ctx, 7); err != nil {
		t.Fatal(err)
	}
	for _, tok := range []string{a, b} {
		if _, _, err := s.RotateRefreshToken(ctx, tok); !errors.Is(err, ErrInvalidRefreshToken) {
			t.Fatalf("токен пользователя 7 пережил отзыв: err=%v", err)
		}
	}
	if id, _, err := s.RotateRefreshToken(ctx, other); err != nil || id != 8 {
		t.Fatalf("токен другого пользователя задет отзывом: id=%d err=%v", id, err)
	}

	fresh, _ := s.IssueRefreshToken(ctx, 7)
	if id, _, err := s.RotateRefreshToken(ctx, fresh); err != nil || id != 7 {
		t.Fatalf("новый токен после отзыва не работает: id=%d err=%v", id, err)
	}
}

// Отзыв у пользователя без токенов — не ошибка.
func TestRevokeUserRefreshTokensEmpty(t *testing.T) {
	s, _ := miniredisService(t)
	if err := s.RevokeUserRefreshTokens(t.Context(), 42); err != nil {
		t.Fatal(err)
	}
}

// Ротация с окном повтора: погашенный токен в течение refreshGraceTTL
// (параллельные запросы одной сессии) получает тот же новый токен, после
// окна — отказ; старый уходит из индекса, новый в нём.
func TestRotateRefreshTokenGraceWindow(t *testing.T) {
	s, srv := miniredisService(t)
	ctx := t.Context()

	old, err := s.IssueRefreshToken(ctx, 7)
	if err != nil {
		t.Fatal(err)
	}
	uid, fresh, err := s.RotateRefreshToken(ctx, old)
	if err != nil || uid != 7 || fresh == "" || fresh == old {
		t.Fatalf("ротация: uid=%d fresh=%q err=%v", uid, fresh, err)
	}
	for range 3 {
		uid2, again, err := s.RotateRefreshToken(ctx, old)
		if err != nil || uid2 != 7 || again != fresh {
			t.Fatalf("повтор в окне: uid=%d token=%q err=%v, ожидали тот же %q", uid2, again, err, fresh)
		}
	}
	if ok, _ := srv.SIsMember(userRefreshTokensKey(7), old); ok {
		t.Fatal("погашенный токен остался в индексе")
	}
	if ok, _ := srv.SIsMember(userRefreshTokensKey(7), fresh); !ok {
		t.Fatal("новый токен не попал в индекс — смена пароля его не отзовёт")
	}

	srv.FastForward(refreshGraceTTL + time.Second)
	if _, _, err := s.RotateRefreshToken(ctx, old); !errors.Is(err, ErrInvalidRefreshToken) {
		t.Fatalf("после окна: err=%v, ожидали ErrInvalidRefreshToken", err)
	}
	// Новый токен живёт своей жизнью и сам ротируется.
	if uid, next, err := s.RotateRefreshToken(ctx, fresh); err != nil || uid != 7 || next == fresh {
		t.Fatalf("ротация нового: uid=%d next=%q err=%v", uid, next, err)
	}
}

// Одновременные обновления одной сессии получают один и тот же новый токен.
func TestRotateRefreshTokenConcurrent(t *testing.T) {
	s, _ := miniredisService(t)
	ctx := t.Context()
	old, _ := s.IssueRefreshToken(ctx, 9)

	var wg sync.WaitGroup
	got := make([]string, 5)
	for i := range got {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, tok, err := s.RotateRefreshToken(ctx, old)
			if err != nil {
				t.Errorf("RotateRefreshToken: %v", err)
			}
			got[i] = tok
		}()
	}
	wg.Wait()
	for _, tok := range got {
		if tok == "" || tok != got[0] {
			t.Fatalf("токены %v — ожидали один и тот же", got)
		}
	}
}

// Отзыв всех токенов (смена пароля) закрывает и окно повтора: погашенный
// токен не воскрешает отозванный новый.
func TestRotateRefreshTokenGraceRespectsRevoke(t *testing.T) {
	s, _ := miniredisService(t)
	ctx := t.Context()
	old, _ := s.IssueRefreshToken(ctx, 11)
	if _, _, err := s.RotateRefreshToken(ctx, old); err != nil {
		t.Fatal(err)
	}
	if err := s.RevokeUserRefreshTokens(ctx, 11); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.RotateRefreshToken(ctx, old); !errors.Is(err, ErrInvalidRefreshToken) {
		t.Fatalf("после отзыва: err=%v, ожидали ErrInvalidRefreshToken", err)
	}
}
