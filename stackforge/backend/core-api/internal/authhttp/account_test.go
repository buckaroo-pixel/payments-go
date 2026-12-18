package authhttp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/go-chi/chi/v5"
	"github.com/redis/go-redis/v9"

	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/auth"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/emailchange"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/emailverify"
	usersdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/users/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/passwordreset"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/mailer"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/ratelimit"
)

// fakeUsers — пользователи в памяти; реализует оба порта адаптера,
// правила смены пароля/подтверждения — настоящие, из users/domain.
type fakeUsers struct {
	mu    sync.Mutex
	users map[int64]*usersdomain.User
	next  int64
}

func (f *fakeUsers) Create(_ context.Context, email, passwordHash, role, nickname, firstName, lastName string) (*usersdomain.User, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.next++
	u := usersdomain.Hydrate(f.next, email, passwordHash, false, role, "u", "", "", "", time.Now(), time.Now())
	f.users[f.next] = u
	return u, nil
}

func (f *fakeUsers) SetPassword(_ context.Context, userID int64, hash string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	u := f.users[userID]
	f.users[userID] = usersdomain.Hydrate(u.ID(), u.Email(), hash, u.EmailVerified(), u.Role(), u.Nickname(), "", "", "", u.CreatedAt(), time.Now())
	return nil
}

func (f *fakeUsers) Touch(context.Context, int64) error { return nil }

func (f *fakeUsers) ChangePassword(_ context.Context, userID int64, current, next string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	_, err := f.users[userID].ChangePassword(current, next)
	return err
}

func (f *fakeUsers) VerifyEmail(_ context.Context, userID int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.users[userID].MarkEmailVerified()
	return nil
}

func (f *fakeUsers) ConfirmPassword(_ context.Context, userID int64, password string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.users[userID].PasswordMatches(password) {
		return apperr.Invalid("пароль указан неверно")
	}
	return nil
}

func (f *fakeUsers) ChangeEmail(_ context.Context, userID int64, newEmail string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	u := f.users[userID]
	f.users[userID] = usersdomain.Hydrate(u.ID(), newEmail, u.PasswordHash(), true, u.Role(), u.Nickname(), "", "", "", u.CreatedAt(), time.Now())
	return nil
}

func (f *fakeUsers) DeleteAccount(_ context.Context, userID int64, password string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.users[userID].PasswordMatches(password) {
		return apperr.Invalid("пароль указан неверно")
	}
	delete(f.users, userID)
	return nil
}

func (f *fakeUsers) GetByID(_ context.Context, id int64) (*usersdomain.User, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.users[id], nil
}

func (f *fakeUsers) GetByEmail(_ context.Context, email string) (*usersdomain.User, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, u := range f.users {
		if u.Email() == email {
			return u, nil
		}
	}
	return nil, nil
}

func (f *fakeUsers) GetByLogin(ctx context.Context, login string) (*usersdomain.User, error) {
	return f.GetByEmail(ctx, login)
}

// fakeMailer запоминает письма; notConfigured — поведение без SMTP.
type fakeMailer struct {
	mu            sync.Mutex
	bodies        []string
	notConfigured bool
}

func (m *fakeMailer) Send(_ context.Context, _, _ string, msg mailer.Message) error {
	if m.notConfigured {
		return mailer.ErrNotConfigured
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.bodies = append(m.bodies, msg.Text)
	return nil
}

type env struct {
	h       http.Handler
	users   *fakeUsers
	mail    *fakeMailer
	authSvc *auth.Service
	redis   *miniredis.Miniredis
}

func newEnv(t *testing.T) *env {
	t.Helper()
	srv := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: srv.Addr()})
	t.Cleanup(func() { _ = client.Close() })

	e := &env{
		users:   &fakeUsers{users: map[int64]*usersdomain.User{}},
		mail:    &fakeMailer{},
		authSvc: auth.NewService("test-secret", client),
		redis:   srv,
	}
	r := chi.NewRouter()
	RegisterRoutes(r, e.authSvc, e.users, e.users, passwordreset.NewService(client), emailverify.NewService(client), emailchange.NewService(client),
		e.mail, "https://web.test", ratelimit.NewLimiter(client), RateLimits{
			Register: 100, Login: 100, Refresh: 100, ForgotPassword: 100, ResetPassword: 100,
			ChangePassword: 100, VerifyEmailRequest: 100, VerifyEmailConfirm: 100,
			EmailChangeRequest: 100, EmailChangeConfirm: 100, SessionsRevoke: 100, DeleteAccount: 100, TerminalTicket: 100,
		})
	e.h = r
	return e
}

func (e *env) do(t *testing.T, path, bearer, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	return rec
}

func (e *env) login(t *testing.T, email, password string) loginResponse {
	t.Helper()
	rec := e.do(t, "/auth/login", "", `{"login":"`+email+`","password":"`+password+`"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("вход %s: код %d, тело %s", email, rec.Code, rec.Body)
	}
	var resp loginResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	return resp
}

var tokenRe = regexp.MustCompile(`/verify-email\?token=([0-9a-f]{64})`)

// Регистрация шлёт письмо подтверждения; ссылка из него подтверждает почту
// ровно один раз.
func TestRegisterSendsVerificationAndConfirm(t *testing.T) {
	e := newEnv(t)
	if rec := e.do(t, "/auth/register", "", `{"email":"new@x.test","password":"password1"}`); rec.Code != http.StatusCreated {
		t.Fatalf("регистрация: код %d, тело %s", rec.Code, rec.Body)
	}
	if len(e.mail.bodies) != 1 {
		t.Fatalf("писем после регистрации: %d, ожидали 1", len(e.mail.bodies))
	}
	m := tokenRe.FindStringSubmatch(e.mail.bodies[0])
	if m == nil || !strings.Contains(e.mail.bodies[0], "https://web.test/verify-email?token=") {
		t.Fatalf("в письме нет ссылки подтверждения: %s", e.mail.bodies[0])
	}

	if rec := e.do(t, "/auth/verify-email/confirm", "", `{"token":"`+m[1]+`"}`); rec.Code != http.StatusOK {
		t.Fatalf("подтверждение: код %d, тело %s", rec.Code, rec.Body)
	}
	if u, _ := e.users.GetByID(context.Background(), 1); !u.EmailVerified() {
		t.Fatal("почта не отмечена подтверждённой")
	}
	if rec := e.do(t, "/auth/verify-email/confirm", "", `{"token":"`+m[1]+`"}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("повторное подтверждение: код %d, ожидали 400", rec.Code)
	}
}

// Без SMTP регистрация и повторный запрос письма проходят как обычно.
func TestVerificationWithoutSMTP(t *testing.T) {
	e := newEnv(t)
	e.mail.notConfigured = true
	if rec := e.do(t, "/auth/register", "", `{"email":"new@x.test","password":"password1"}`); rec.Code != http.StatusCreated {
		t.Fatalf("регистрация без SMTP: код %d", rec.Code)
	}
	access := e.login(t, "new@x.test", "password1").AccessToken
	rec := e.do(t, "/auth/verify-email/request", access, `{}`)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "sent") {
		t.Fatalf("запрос письма без SMTP: код %d, тело %s", rec.Code, rec.Body)
	}
}

// Повторный запрос письма: требует входа; уже подтверждённой почте письмо
// не шлётся.
func TestRequestVerification(t *testing.T) {
	e := newEnv(t)
	e.do(t, "/auth/register", "", `{"email":"new@x.test","password":"password1"}`)
	if rec := e.do(t, "/auth/verify-email/request", "", `{}`); rec.Code != http.StatusUnauthorized {
		t.Fatalf("без токена: код %d, ожидали 401", rec.Code)
	}
	access := e.login(t, "new@x.test", "password1").AccessToken
	if rec := e.do(t, "/auth/verify-email/request", access, `{}`); rec.Code != http.StatusOK || len(e.mail.bodies) != 2 {
		t.Fatalf("повторное письмо: код %d, писем %d", rec.Code, len(e.mail.bodies))
	}
	_ = e.users.VerifyEmail(context.Background(), 1)
	rec := e.do(t, "/auth/verify-email/request", access, `{}`)
	if !strings.Contains(rec.Body.String(), "already_verified") || len(e.mail.bodies) != 2 {
		t.Fatalf("подтверждённой почте письмо не нужно: тело %s, писем %d", rec.Body, len(e.mail.bodies))
	}
}

// Смена пароля: неверный текущий — 400; успех — старые refresh-токены
// отозваны, новая пара из ответа работает, вход только с новым паролем.
func TestChangePassword(t *testing.T) {
	e := newEnv(t)
	e.do(t, "/auth/register", "", `{"email":"me@x.test","password":"password1"}`)
	other := e.login(t, "me@x.test", "password1") // «другой браузер»
	current := e.login(t, "me@x.test", "password1")

	if rec := e.do(t, "/me/password", current.AccessToken, `{"current_password":"wrong-pass","new_password":"password2"}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("неверный текущий: код %d, ожидали 400", rec.Code)
	}
	if rec := e.do(t, "/me/password", current.AccessToken, `{"current_password":"password1","new_password":"short"}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("короткий новый: код %d, ожидали 400", rec.Code)
	}
	if rec := e.do(t, "/me/password", "", `{"current_password":"password1","new_password":"password2"}`); rec.Code != http.StatusUnauthorized {
		t.Fatalf("без токена: код %d, ожидали 401", rec.Code)
	}

	rec := e.do(t, "/me/password", current.AccessToken, `{"current_password":"password1","new_password":"password2"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("смена пароля: код %d, тело %s", rec.Code, rec.Body)
	}
	var fresh loginResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &fresh); err != nil || fresh.RefreshToken == "" || fresh.AccessToken == "" {
		t.Fatalf("в ответе нет новой пары: %s", rec.Body)
	}

	for name, tok := range map[string]string{"другой сессии": other.RefreshToken, "текущей сессии": current.RefreshToken} {
		if rec := e.do(t, "/auth/refresh", "", `{"refresh_token":"`+tok+`"}`); rec.Code != http.StatusBadRequest {
			t.Errorf("старый refresh-токен %s пережил смену пароля: код %d", name, rec.Code)
		}
	}
	if rec := e.do(t, "/auth/refresh", "", `{"refresh_token":"`+fresh.RefreshToken+`"}`); rec.Code != http.StatusOK {
		t.Fatalf("новый refresh-токен не работает: код %d", rec.Code)
	}
	if rec := e.do(t, "/auth/login", "", `{"login":"me@x.test","password":"password1"}`); rec.Code == http.StatusOK {
		t.Fatal("старый пароль всё ещё подходит")
	}
	e.redis.FastForward(auth.LoginDelayBase) // пауза после неудачного входа
	e.login(t, "me@x.test", "password2")
}

// Сброс пароля по ссылке тоже гасит прежние сессии.
func TestResetPasswordRevokesSessions(t *testing.T) {
	e := newEnv(t)
	e.do(t, "/auth/register", "", `{"email":"me@x.test","password":"password1"}`)
	old := e.login(t, "me@x.test", "password1")

	e.do(t, "/auth/forgot-password", "", `{"email":"me@x.test"}`)
	last := e.mail.bodies[len(e.mail.bodies)-1]
	m := regexp.MustCompile(`reset-password\?token=([0-9a-f]{64})`).FindStringSubmatch(last)
	if m == nil {
		t.Fatalf("нет ссылки сброса в письме: %s", last)
	}
	if rec := e.do(t, "/auth/reset-password", "", `{"token":"`+m[1]+`","password":"password2"}`); rec.Code != http.StatusOK {
		t.Fatalf("сброс: код %d, тело %s", rec.Code, rec.Body)
	}
	if rec := e.do(t, "/auth/refresh", "", `{"refresh_token":"`+old.RefreshToken+`"}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("сессия пережила сброс пароля: код %d", rec.Code)
	}
}

// Каждая неудача удваивает паузу: во время неё даже верный пароль получает
// 429 с Retry-After; после паузы вход работает и сбрасывает счётчик.
func TestLoginBackoff(t *testing.T) {
	e := newEnv(t)
	e.do(t, "/auth/register", "", `{"email":"me@x.test","password":"password1"}`)
	bad := `{"login":"me@x.test","password":"wrong-pass"}`
	good := `{"login":"me@x.test","password":"password1"}`

	if rec := e.do(t, "/auth/login", "", bad); rec.Code != http.StatusBadRequest {
		t.Fatalf("неверный пароль: код %d", rec.Code)
	}
	rec := e.do(t, "/auth/login", "", good)
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") != "1" {
		t.Fatalf("во время паузы: код %d, Retry-After %q", rec.Code, rec.Header().Get("Retry-After"))
	}

	e.redis.FastForward(time.Second)
	if rec := e.do(t, "/auth/login", "", bad); rec.Code != http.StatusBadRequest {
		t.Fatalf("вторая неудача: код %d", rec.Code)
	}
	if rec := e.do(t, "/auth/login", "", good); rec.Header().Get("Retry-After") != "2" {
		t.Fatalf("пауза после второй неудачи: Retry-After %q, ожидали 2", rec.Header().Get("Retry-After"))
	}

	e.redis.FastForward(2 * time.Second)
	if rec := e.do(t, "/auth/login", "", good); rec.Code != http.StatusOK {
		t.Fatalf("после паузы: код %d", rec.Code)
	}
	// Успех сбросил счётчик: следующая неудача снова с базовой паузы.
	e.do(t, "/auth/login", "", bad)
	if rec := e.do(t, "/auth/login", "", good); rec.Header().Get("Retry-After") != "1" {
		t.Fatalf("после сброса: Retry-After %q, ожидали 1", rec.Header().Get("Retry-After"))
	}
}
