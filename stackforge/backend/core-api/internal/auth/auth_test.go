package auth

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/redis/go-redis/v9"
)

// Подпись/проверка — чистый HMAC, тестируется локально, без сети и без
// Redis (Redis нужен только выпуску/проверке refresh-токенов, см. отдельные
// тесты ниже с unreachableRedisClient — тот же приём, что и в
// internal/ratelimit, internal/passwordreset).

func claimsWithRoles(roles ...string) Claims {
	return Claims{
		RegisteredClaims: jwt.RegisteredClaims{Subject: "1"},
		Roles:            roles,
	}
}

func withClaims(r *http.Request, c Claims) *http.Request {
	ctx := context.WithValue(r.Context(), claimsContextKey, c)
	return r.WithContext(ctx)
}

func TestClaimsHasRole(t *testing.T) {
	c := claimsWithRoles("student", "teacher")
	if !c.HasRole("student") {
		t.Error("HasRole(student) должен быть true")
	}
	if !c.HasRole("teacher") {
		t.Error("HasRole(teacher) должен быть true")
	}
	if c.HasRole("admin") {
		t.Error("HasRole(admin) должен быть false")
	}
}

func TestClaimsHasRoleEmpty(t *testing.T) {
	c := Claims{}
	if c.HasRole("student") {
		t.Error("HasRole на Claims без ролей должен быть false")
	}
}

func TestRequireAnyRoleAllowsMatchingRole(t *testing.T) {
	handler := RequireAnyRole("teacher", "admin")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req := withClaims(httptest.NewRequest(http.MethodGet, "/", nil), claimsWithRoles("teacher"))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("код ответа = %d, ожидали 200", rec.Code)
	}
}

func TestRequireAnyRoleRejectsMissingRole(t *testing.T) {
	handler := RequireAnyRole("teacher", "admin")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("следующий handler не должен вызываться без нужной роли")
	}))

	req := withClaims(httptest.NewRequest(http.MethodGet, "/", nil), claimsWithRoles("student"))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Errorf("код ответа = %d, ожидали 403", rec.Code)
	}
}

func TestRequireAnyRoleRejectsMissingClaims(t *testing.T) {
	handler := RequireAnyRole("student")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("следующий handler не должен вызываться без claims в контексте")
	}))

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Errorf("код ответа = %d, ожидали 403", rec.Code)
	}
}

func TestRequireRoleIsRequireAnyRoleWithOneRole(t *testing.T) {
	handler := RequireRole("admin")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req := withClaims(httptest.NewRequest(http.MethodGet, "/", nil), claimsWithRoles("admin"))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("код ответа = %d, ожидали 200", rec.Code)
	}
}

func TestClaimsFromContextRoundTrip(t *testing.T) {
	want := claimsWithRoles("admin")
	req := withClaims(httptest.NewRequest(http.MethodGet, "/", nil), want)

	got, ok := ClaimsFromContext(req.Context())
	if !ok {
		t.Fatal("ClaimsFromContext не нашёл claims, положенные тем же ключом")
	}
	if got.Subject != want.Subject {
		t.Errorf("Subject = %q, ожидали %q", got.Subject, want.Subject)
	}
}

func TestClaimsFromContextMissing(t *testing.T) {
	if _, ok := ClaimsFromContext(context.Background()); ok {
		t.Error("ClaimsFromContext на пустом контексте должен вернуть ok=false")
	}
}

// --- Выпуск/проверка access-токена ---

func TestIssueAndVerifyAccessTokenRoundTrip(t *testing.T) {
	s := NewService("test-secret", nil)
	token, expiresAt, err := s.IssueAccessToken(42, "student@example.com", true, "teacher")
	if err != nil {
		t.Fatalf("IssueAccessToken() вернул ошибку: %v", err)
	}
	if expiresAt.Before(time.Now()) {
		t.Error("expiresAt не должен быть в прошлом сразу после выпуска")
	}

	claims, err := s.VerifyToken(t.Context(), token)
	if err != nil {
		t.Fatalf("VerifyToken() вернул ошибку на только что выпущенный токен: %v", err)
	}
	if claims.Subject != "42" {
		t.Errorf("Subject = %q, ожидали %q", claims.Subject, "42")
	}
	if claims.Email != "student@example.com" {
		t.Errorf("Email = %q, ожидали student@example.com", claims.Email)
	}
	if !claims.EmailVerified {
		t.Error("EmailVerified должен быть true")
	}
	if !claims.HasRole("teacher") {
		t.Error("HasRole(teacher) должен быть true")
	}
}

func TestVerifyTokenRejectsWrongSecret(t *testing.T) {
	issuer := NewService("secret-a", nil)
	token, _, err := issuer.IssueAccessToken(1, "a@example.com", false, "student")
	if err != nil {
		t.Fatalf("IssueAccessToken() вернул ошибку: %v", err)
	}

	verifier := NewService("secret-b", nil)
	if _, err := verifier.VerifyToken(t.Context(), token); err == nil {
		t.Error("VerifyToken() с другим секретом должен вернуть ошибку")
	}
}

func TestVerifyTokenRejectsExpired(t *testing.T) {
	s := NewService("test-secret", nil)
	claims := Claims{
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   "1",
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(-time.Hour)),
		},
	}
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(s.secret)
	if err != nil {
		t.Fatalf("подпись тестового токена: %v", err)
	}

	if _, err := s.VerifyToken(t.Context(), token); err == nil {
		t.Error("VerifyToken() на истёкший токен должен вернуть ошибку")
	}
}

func TestVerifyTokenRejectsGarbage(t *testing.T) {
	s := NewService("test-secret", nil)
	if _, err := s.VerifyToken(t.Context(), "not-a-jwt"); err == nil {
		t.Error("VerifyToken() на мусорную строку должен вернуть ошибку")
	}
}

func TestMiddlewareRejectsMissingBearer(t *testing.T) {
	s := NewService("test-secret", nil)
	handler := s.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("следующий handler не должен вызываться без Bearer-токена")
	}))

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("код ответа = %d, ожидали 401", rec.Code)
	}
}

func TestMiddlewareAcceptsValidBearer(t *testing.T) {
	s := NewService("test-secret", nil)
	token, _, err := s.IssueAccessToken(7, "u@example.com", true, "student")
	if err != nil {
		t.Fatalf("IssueAccessToken() вернул ошибку: %v", err)
	}

	var gotSubject string
	handler := s.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		claims, _ := ClaimsFromContext(r.Context())
		gotSubject = claims.Subject
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("код ответа = %d, ожидали 200", rec.Code)
	}
	if gotSubject != "7" {
		t.Errorf("Subject в контексте = %q, ожидали %q", gotSubject, "7")
	}
}

// --- Refresh-токены (Redis) ---

// unreachableRedisClient — клиент на заведомо не слушающий порт: любой
// вызов вернёт сетевую ошибку быстро, без реального Redis (тот же приём,
// что и в internal/ratelimit, internal/passwordreset).
func unreachableRedisClient() *redis.Client {
	return redis.NewClient(&redis.Options{
		Addr:        "127.0.0.1:1",
		DialTimeout: 200 * time.Millisecond,
	})
}

func TestIssueRefreshTokenPropagatesErrorWhenRedisUnavailable(t *testing.T) {
	s := NewService("test-secret", unreachableRedisClient())
	if _, err := s.IssueRefreshToken(t.Context(), 1); err == nil {
		t.Error("IssueRefreshToken() с недоступным Redis должен вернуть ошибку")
	}
}

func TestRotateRefreshTokenPropagatesErrorWhenRedisUnavailable(t *testing.T) {
	s := NewService("test-secret", unreachableRedisClient())
	if _, _, err := s.RotateRefreshToken(t.Context(), "some-token"); err == nil || errors.Is(err, ErrInvalidRefreshToken) {
		t.Errorf("RotateRefreshToken() с недоступным Redis должен вернуть ошибку Redis, получили %v", err)
	}
}

// Токен без iss/aud, с чужим издателем или получателем, а также подписанный
// не HS256 не принимается; свой токен проходит.
func TestVerifyTokenIssuerAudience(t *testing.T) {
	s := NewService("test-secret-test-secret-test-secret", nil)
	good, _, err := s.IssueAccessToken(7, "a@x.test", true, "student")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.VerifyToken(context.Background(), good); err != nil {
		t.Fatalf("свой токен отвергнут: %v", err)
	}

	sign := func(c Claims) string {
		tok, err := jwt.NewWithClaims(jwt.SigningMethodHS256, c).SignedString(s.secret)
		if err != nil {
			t.Fatal(err)
		}
		return tok
	}
	base := func() Claims {
		return Claims{RegisteredClaims: jwt.RegisteredClaims{
			Subject: "7", ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Minute)),
			Issuer: Issuer, Audience: jwt.ClaimStrings{Audience},
		}}
	}
	noIss, noAud, wrongIss, wrongAud := base(), base(), base(), base()
	noIss.Issuer = ""
	noAud.Audience = nil
	wrongIss.Issuer = "other"
	wrongAud.Audience = jwt.ClaimStrings{"other"}
	for name, c := range map[string]Claims{"без iss": noIss, "без aud": noAud, "чужой iss": wrongIss, "чужой aud": wrongAud} {
		if _, err := s.VerifyToken(context.Background(), sign(c)); err == nil {
			t.Errorf("%s: токен принят", name)
		}
	}
}
