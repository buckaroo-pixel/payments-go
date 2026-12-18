package auth

import (
	"testing"
)

// Вход открывает сессию со сведениями об устройстве; ротация токена сохраняет
// сессию (тот же id), а не плодит новую.
func TestSessionSurvivesRotation(t *testing.T) {
	s, _ := miniredisService(t)
	ctx := t.Context()

	tok, err := s.StartSession(ctx, 7, SessionMeta{IP: "203.0.113.5", UserAgent: "Mozilla/5.0 Chrome"})
	if err != nil {
		t.Fatal(err)
	}
	sid := SessionIDOf(tok)

	_, next, err := s.RotateRefreshToken(ctx, tok)
	if err != nil {
		t.Fatal(err)
	}
	if SessionIDOf(next) != sid {
		t.Fatalf("после ротации id сессии %q, ожидали %q", SessionIDOf(next), sid)
	}
	list, err := s.ListSessions(ctx, 7)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].ID != sid || list[0].IP != "203.0.113.5" || list[0].UserAgent != "Mozilla/5.0 Chrome" {
		t.Fatalf("сессии = %+v", list)
	}
	if list[0].CreatedAt.IsZero() || list[0].LastSeen.IsZero() {
		t.Fatalf("не заполнены времена: %+v", list[0])
	}
}

// Токен старого формата (без точки) при ротации становится токеном сессии
// с id из своих первых символов.
func TestLegacyTokenRotatesIntoSession(t *testing.T) {
	s, _ := miniredisService(t)
	ctx := t.Context()
	legacy := "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	if err := s.saveRefreshToken(ctx, 5, legacy); err != nil {
		t.Fatal(err)
	}
	_, next, err := s.RotateRefreshToken(ctx, legacy)
	if err != nil {
		t.Fatal(err)
	}
	if SessionIDOf(next) != "0123456789abcdef" {
		t.Fatalf("id сессии %q", SessionIDOf(next))
	}
	list, _ := s.ListSessions(ctx, 5)
	if len(list) != 1 {
		t.Fatalf("сессий %d, ожидали 1", len(list))
	}
}

// Завершение одной сессии не трогает остальные и чужие; токен завершённой
// больше не обновляется.
func TestRevokeSession(t *testing.T) {
	s, _ := miniredisService(t)
	ctx := t.Context()
	a, _ := s.StartSession(ctx, 7, SessionMeta{UserAgent: "A"})
	b, _ := s.StartSession(ctx, 7, SessionMeta{UserAgent: "B"})
	other, _ := s.StartSession(ctx, 8, SessionMeta{})

	if ok, err := s.RevokeSession(ctx, 7, SessionIDOf(other)); err != nil || ok {
		t.Fatalf("чужая сессия: ok=%v err=%v, ожидали false", ok, err)
	}
	if ok, err := s.RevokeSession(ctx, 7, SessionIDOf(a)); err != nil || !ok {
		t.Fatalf("своя сессия: ok=%v err=%v", ok, err)
	}
	if _, _, err := s.RotateRefreshToken(ctx, a); err == nil {
		t.Fatal("токен завершённой сессии не должен обновляться")
	}
	if _, _, err := s.RotateRefreshToken(ctx, b); err != nil {
		t.Fatalf("другая сессия пострадала: %v", err)
	}
	if _, _, err := s.RotateRefreshToken(ctx, other); err != nil {
		t.Fatalf("чужая сессия пострадала: %v", err)
	}
	if ok, _ := s.RevokeSession(ctx, 7, SessionIDOf(a)); ok {
		t.Fatal("повторное завершение должно вернуть false")
	}
}

// «Выйти на других» оставляет только текущую сессию.
func TestRevokeOtherSessions(t *testing.T) {
	s, _ := miniredisService(t)
	ctx := t.Context()
	keep, _ := s.StartSession(ctx, 7, SessionMeta{})
	s.StartSession(ctx, 7, SessionMeta{})
	s.StartSession(ctx, 7, SessionMeta{})

	n, err := s.RevokeOtherSessions(ctx, 7, SessionIDOf(keep))
	if err != nil || n != 2 {
		t.Fatalf("завершено %d (err=%v), ожидали 2", n, err)
	}
	list, _ := s.ListSessions(ctx, 7)
	if len(list) != 1 || list[0].ID != SessionIDOf(keep) {
		t.Fatalf("осталось %+v", list)
	}
}

// Отзыв всех токенов (смена пароля) убирает и записи о сессиях.
func TestRevokeAllClearsSessions(t *testing.T) {
	s, _ := miniredisService(t)
	ctx := t.Context()
	s.StartSession(ctx, 7, SessionMeta{})
	if err := s.RevokeUserRefreshTokens(ctx, 7); err != nil {
		t.Fatal(err)
	}
	if list, _ := s.ListSessions(ctx, 7); len(list) != 0 {
		t.Fatalf("сессий %d, ожидали 0", len(list))
	}
}

// access-токен несёт id сессии.
func TestAccessTokenCarriesSessionID(t *testing.T) {
	s, _ := miniredisService(t)
	tok, _, err := s.IssueSessionAccessToken(1, "a@x.test", true, "student", "abc123")
	if err != nil {
		t.Fatal(err)
	}
	claims, err := s.VerifyToken(t.Context(), tok)
	if err != nil || claims.SessionID != "abc123" {
		t.Fatalf("claims=%+v err=%v", claims, err)
	}
}
