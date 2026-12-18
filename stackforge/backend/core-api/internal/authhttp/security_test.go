package authhttp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
)

// doAs — запрос произвольным методом с Bearer и User-Agent.
func (e *env) doAs(t *testing.T, method, path, bearer, body, ua string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	if ua != "" {
		req.Header.Set("User-Agent", ua)
	}
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	return rec
}

// loginAs — вход с заданным User-Agent (как пробрасывает веб-сервер).
func (e *env) loginAs(t *testing.T, email, password, ua string) loginResponse {
	t.Helper()
	rec := e.doAs(t, http.MethodPost, "/auth/login", "", `{"login":"`+email+`","password":"`+password+`"}`, ua)
	if rec.Code != http.StatusOK {
		t.Fatalf("вход: код %d, тело %s", rec.Code, rec.Body)
	}
	var resp loginResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	return resp
}

type sessionsResponse struct {
	Items []sessionDTO `json:"items"`
}

func (e *env) sessions(t *testing.T, access string) []sessionDTO {
	t.Helper()
	rec := e.doAs(t, http.MethodGet, "/me/sessions", access, "", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("список сессий: код %d, тело %s", rec.Code, rec.Body)
	}
	var resp sessionsResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	return resp.Items
}

const (
	chromeLinux = "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0 Safari/537.36"
	safariIOS   = "Mozilla/5.0 (iPhone; CPU iPhone OS 17_5 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.5 Mobile/15E148 Safari/604.1"
)

func TestDeviceLabel(t *testing.T) {
	cases := map[string]string{
		"":          "Неизвестное устройство",
		chromeLinux: "Chrome · Linux",
		safariIOS:   "Safari · iOS",
		"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 Chrome/126.0 Safari/537.36 Edg/126.0": "Edge · Windows",
		"Mozilla/5.0 (Macintosh; Intel Mac OS X 10.15; rv:127.0) Gecko/20100101 Firefox/127.0":              "Firefox · macOS",
		"curl/8.0": "Браузер",
	}
	for ua, want := range cases {
		if got := deviceLabel(ua); got != want {
			t.Errorf("deviceLabel(%q) = %q, ожидали %q", ua, got, want)
		}
	}
}

// Список сессий показывает устройства, текущая помечена; завершение чужой
// сессии не трогает текущую, а «выйти на других» оставляет одну.
func TestSessionsFlow(t *testing.T) {
	e := newEnv(t)
	e.do(t, "/auth/register", "", `{"email":"me@x.test","password":"password1"}`)
	phone := e.loginAs(t, "me@x.test", "password1", safariIOS)
	laptop := e.loginAs(t, "me@x.test", "password1", chromeLinux)

	if rec := e.doAs(t, http.MethodGet, "/me/sessions", "", "", ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("без токена: код %d", rec.Code)
	}
	list := e.sessions(t, laptop.AccessToken)
	if len(list) != 2 {
		t.Fatalf("сессий %d, ожидали 2: %+v", len(list), list)
	}
	var current, other sessionDTO
	for _, s := range list {
		if s.Current {
			current = s
		} else {
			other = s
		}
	}
	if current.Device != "Chrome · Linux" || other.Device != "Safari · iOS" {
		t.Fatalf("устройства: current=%q other=%q", current.Device, other.Device)
	}

	if rec := e.doAs(t, http.MethodDelete, "/me/sessions/"+current.ID, laptop.AccessToken, "", ""); rec.Code != http.StatusBadRequest {
		t.Fatalf("завершение текущей: код %d, ожидали 400", rec.Code)
	}
	if rec := e.doAs(t, http.MethodDelete, "/me/sessions/"+other.ID, laptop.AccessToken, "", ""); rec.Code != http.StatusNoContent {
		t.Fatalf("завершение чужой: код %d, тело %s", rec.Code, rec.Body)
	}
	if rec := e.do(t, "/auth/refresh", "", `{"refresh_token":"`+phone.RefreshToken+`"}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("завершённая сессия обновилась: код %d", rec.Code)
	}
	if rec := e.doAs(t, http.MethodDelete, "/me/sessions/"+other.ID, laptop.AccessToken, "", ""); rec.Code != http.StatusNotFound {
		t.Fatalf("повторное завершение: код %d, ожидали 404", rec.Code)
	}

	e.loginAs(t, "me@x.test", "password1", safariIOS)
	e.loginAs(t, "me@x.test", "password1", safariIOS)
	rec := e.doAs(t, http.MethodPost, "/me/sessions/revoke-others", laptop.AccessToken, "", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"revoked":2`) {
		t.Fatalf("выйти на других: код %d, тело %s", rec.Code, rec.Body)
	}
	if left := e.sessions(t, laptop.AccessToken); len(left) != 1 || !left[0].Current {
		t.Fatalf("после «на других» осталось %+v", left)
	}
	// Сессия переживает обновление токена и остаётся текущей.
	rec = e.do(t, "/auth/refresh", "", `{"refresh_token":"`+laptop.RefreshToken+`"}`)
	var refreshed loginResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &refreshed)
	if left := e.sessions(t, refreshed.AccessToken); len(left) != 1 || !left[0].Current {
		t.Fatalf("после обновления токена сессия потерялась: %+v", left)
	}
}

var changeLinkRe = regexp.MustCompile(`/confirm-email-change\?token=([0-9a-f]{64})`)

// Смена почты: нужен пароль, занятый адрес отклоняется, ссылка уходит на новый
// адрес (старому — уведомление), подтверждение меняет почту ровно один раз.
func TestEmailChangeFlow(t *testing.T) {
	e := newEnv(t)
	e.do(t, "/auth/register", "", `{"email":"me@x.test","password":"password1"}`)
	e.do(t, "/auth/register", "", `{"email":"busy@x.test","password":"password1"}`)
	access := e.login(t, "me@x.test", "password1").AccessToken
	mailBefore := len(e.mail.bodies)

	post := func(body string) *httptest.ResponseRecorder {
		return e.doAs(t, http.MethodPost, "/me/email", access, body, "")
	}
	if rec := post(`{"new_email":"new@x.test","password":"wrong-pass"}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("неверный пароль: код %d", rec.Code)
	}
	if rec := post(`{"new_email":"busy@x.test","password":"password1"}`); rec.Code != http.StatusConflict {
		t.Fatalf("занятая почта: код %d, ожидали 409", rec.Code)
	}
	if rec := post(`{"new_email":"me@x.test","password":"password1"}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("та же почта: код %d", rec.Code)
	}
	if rec := post(`{"new_email":"nonsense","password":"password1"}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("некорректная почта: код %d", rec.Code)
	}
	if len(e.mail.bodies) != mailBefore {
		t.Fatal("при отказах письма уходить не должны")
	}

	if rec := post(`{"new_email":"new@x.test","password":"password1"}`); rec.Code != http.StatusOK {
		t.Fatalf("запрос смены: код %d, тело %s", rec.Code, rec.Body)
	}
	if len(e.mail.bodies) != mailBefore+2 {
		t.Fatalf("писем %d, ожидали 2 (новому адресу ссылка, старому уведомление)", len(e.mail.bodies)-mailBefore)
	}
	var token string
	for _, b := range e.mail.bodies[mailBefore:] {
		if m := changeLinkRe.FindStringSubmatch(b); m != nil {
			token = m[1]
		}
	}
	if token == "" {
		t.Fatalf("нет ссылки подтверждения в письмах: %v", e.mail.bodies[mailBefore:])
	}

	rec := e.doAs(t, http.MethodGet, "/me/email-change", access, "", "")
	if !strings.Contains(rec.Body.String(), "new@x.test") {
		t.Fatalf("ожидающая смена: %s", rec.Body)
	}
	if u, _ := e.users.GetByID(context.Background(), 1); u.Email() != "me@x.test" {
		t.Fatal("почта изменилась до подтверждения")
	}

	if rec := e.do(t, "/auth/email-change/confirm", "", `{"token":"`+token+`"}`); rec.Code != http.StatusOK {
		t.Fatalf("подтверждение: код %d, тело %s", rec.Code, rec.Body)
	}
	if u, _ := e.users.GetByID(context.Background(), 1); u.Email() != "new@x.test" || !u.EmailVerified() {
		t.Fatalf("почта после подтверждения: %q verified=%v", u.Email(), u.EmailVerified())
	}
	if rec := e.do(t, "/auth/email-change/confirm", "", `{"token":"`+token+`"}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("повторное подтверждение: код %d, ожидали 400", rec.Code)
	}
	e.login(t, "new@x.test", "password1")
}

// Отмена смены гасит ссылку.
func TestEmailChangeCancel(t *testing.T) {
	e := newEnv(t)
	e.do(t, "/auth/register", "", `{"email":"me@x.test","password":"password1"}`)
	access := e.login(t, "me@x.test", "password1").AccessToken
	mailBefore := len(e.mail.bodies)
	e.doAs(t, http.MethodPost, "/me/email", access, `{"new_email":"new@x.test","password":"password1"}`, "")
	var token string
	for _, b := range e.mail.bodies[mailBefore:] {
		if m := changeLinkRe.FindStringSubmatch(b); m != nil {
			token = m[1]
		}
	}
	if rec := e.doAs(t, http.MethodDelete, "/me/email-change", access, "", ""); rec.Code != http.StatusNoContent {
		t.Fatalf("отмена: код %d", rec.Code)
	}
	if rec := e.do(t, "/auth/email-change/confirm", "", `{"token":"`+token+`"}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("ссылка после отмены: код %d, ожидали 400", rec.Code)
	}
	if rec := e.doAs(t, http.MethodGet, "/me/email-change", access, "", ""); strings.Contains(rec.Body.String(), "new@x.test") {
		t.Fatalf("ожидающая смена после отмены: %s", rec.Body)
	}
}

// Удаление аккаунта: нужен верный пароль; после удаления вход невозможен, а
// refresh-токены погашены.
func TestDeleteAccount(t *testing.T) {
	e := newEnv(t)
	e.do(t, "/auth/register", "", `{"email":"me@x.test","password":"password1"}`)
	session := e.login(t, "me@x.test", "password1")

	if rec := e.doAs(t, http.MethodDelete, "/me", session.AccessToken, `{"password":""}`, ""); rec.Code != http.StatusBadRequest {
		t.Fatalf("без пароля: код %d", rec.Code)
	}
	if rec := e.doAs(t, http.MethodDelete, "/me", session.AccessToken, `{"password":"wrong-pass"}`, ""); rec.Code != http.StatusBadRequest {
		t.Fatalf("неверный пароль: код %d", rec.Code)
	}
	if rec := e.doAs(t, http.MethodDelete, "/me", "", `{"password":"password1"}`, ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("без токена: код %d", rec.Code)
	}
	if rec := e.doAs(t, http.MethodDelete, "/me", session.AccessToken, `{"password":"password1"}`, ""); rec.Code != http.StatusNoContent {
		t.Fatalf("удаление: код %d, тело %s", rec.Code, rec.Body)
	}
	if rec := e.do(t, "/auth/login", "", `{"login":"me@x.test","password":"password1"}`); rec.Code == http.StatusOK {
		t.Fatal("после удаления вход всё ещё работает")
	}
	if rec := e.do(t, "/auth/refresh", "", `{"refresh_token":"`+session.RefreshToken+`"}`); rec.Code == http.StatusOK {
		t.Fatal("refresh-токен удалённого аккаунта жив")
	}
}
