package auth

import (
	"testing"
	"time"
)

// Пауза после каждой неудачи вдвое длиннее предыдущей, упирается в потолок;
// логин без учёта регистра, другой аккаунт не затронут.
func TestLoginThrottleBackoff(t *testing.T) {
	s, srv := miniredisService(t)
	ctx := t.Context()

	if d := s.LoginRetryAfter(ctx, "alice"); d != 0 {
		t.Fatalf("пауза до первой неудачи: %v", d)
	}
	want := LoginDelayBase
	for i := 1; i <= 5; i++ {
		s.RecordLoginFailure(ctx, "Alice")
		got := s.LoginRetryAfter(ctx, "alice")
		if got <= want/2 || got > want {
			t.Fatalf("неудача %d: пауза %v, ожидали около %v", i, got, want)
		}
		if other := s.LoginRetryAfter(ctx, "bob"); other != 0 {
			t.Fatalf("пауза задела другой аккаунт: %v", other)
		}
		srv.FastForward(want) // дождались конца паузы
		want *= 2
	}

	// Много неудач — потолок.
	for i := 0; i < 40; i++ {
		s.RecordLoginFailure(ctx, "alice")
	}
	if got := s.LoginRetryAfter(ctx, "alice"); got > LoginDelayMax || got < LoginDelayMax-time.Second {
		t.Fatalf("пауза %v, ожидали потолок %v", got, LoginDelayMax)
	}
}

// Успешный вход сбрасывает паузу и счётчик; без ошибок час — счётчик забыт.
func TestLoginThrottleReset(t *testing.T) {
	s, srv := miniredisService(t)
	ctx := t.Context()

	for i := 0; i < 5; i++ {
		s.RecordLoginFailure(ctx, "alice")
	}
	s.ResetLoginFailures(ctx, "alice")
	if d := s.LoginRetryAfter(ctx, "alice"); d != 0 {
		t.Fatalf("пауза после сброса: %v", d)
	}
	s.RecordLoginFailure(ctx, "alice")
	if d := s.LoginRetryAfter(ctx, "alice"); d > LoginDelayBase {
		t.Fatalf("после сброса пауза началась не с базовой: %v", d)
	}

	for i := 0; i < 5; i++ {
		s.RecordLoginFailure(ctx, "carol")
	}
	srv.FastForward(LoginFailureMemory + time.Second)
	s.RecordLoginFailure(ctx, "carol")
	if d := s.LoginRetryAfter(ctx, "carol"); d > LoginDelayBase {
		t.Fatalf("счётчик не забылся за час: пауза %v", d)
	}
}
