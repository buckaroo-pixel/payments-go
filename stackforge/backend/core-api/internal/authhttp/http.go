package authhttp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/auth"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/emailchange"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/emailverify"
	usersport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/users/application/port"
	usersdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/users/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/passwordreset"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/httpx"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/mailer"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/ratelimit"
)

// RateLimits — пороги лимитов маршрутов пакета. Публичные (вне
// authSvc.Middleware) считаются по IP; ChangePassword и
// VerifyEmailRequest — по пользователю (маршруты под authSvc.Middleware).
type RateLimits struct {
	Register           int
	Login              int
	Refresh            int
	ForgotPassword     int
	ResetPassword      int
	ChangePassword     int
	VerifyEmailRequest int
	VerifyEmailConfirm int
	// Смена почты, сессии, удаление аккаунта.
	EmailChangeRequest int
	EmailChangeConfirm int
	SessionsRevoke     int
	DeleteAccount      int
	// TerminalTicket — выпуск одноразового тикета терминала песочницы.
	TerminalTicket int
}

// RegisterRoutes монтирует HTTP-адаптер контекста аутентификации.
func RegisterRoutes(r chi.Router, authSvc *auth.Service, usersCmd UsersCommand, usersQry UsersQuery, passwordResetSvc *passwordreset.Service, emailVerifySvc *emailverify.Service, emailChangeSvc *emailchange.Service, mailerClient mailer.Mailer, webPublicURL string, limiter *ratelimit.Limiter, limits RateLimits) {
	h := &handler{
		auth: authSvc, usersCommand: usersCmd, usersQuery: usersQry, passwordReset: passwordResetSvc,
		emailVerify: emailVerifySvc, emailChange: emailChangeSvc, mailer: mailerClient, webPublicURL: webPublicURL,
	}

	r.With(limiter.Middleware("register", limits.Register, time.Minute, ratelimit.ByIP)).Post("/auth/register", h.handleRegister)
	r.With(limiter.Middleware("login", limits.Login, time.Minute, ratelimit.ByIP)).Post("/auth/login", h.handleLogin)
	r.With(limiter.Middleware("refresh", limits.Refresh, time.Minute, ratelimit.ByIP)).Post("/auth/refresh", h.handleRefresh)
	r.Post("/auth/logout", h.handleLogout)
	r.With(limiter.Middleware("forgot-password", limits.ForgotPassword, time.Minute, ratelimit.ByIP)).Post("/auth/forgot-password", h.handleForgotPassword)
	r.With(limiter.Middleware("reset-password", limits.ResetPassword, time.Minute, ratelimit.ByIP)).Post("/auth/reset-password", h.handleResetPassword)
	r.With(limiter.Middleware("verify-email-confirm", limits.VerifyEmailConfirm, time.Minute, ratelimit.ByIP)).Post("/auth/verify-email/confirm", h.handleConfirmEmail)

	// Под authSvc.Middleware: действие от имени текущего пользователя. Не в
	// общей группе httpserver — обработчикам нужен auth.Service (отзыв и
	// выпуск токенов) и почта, а это забота именно этого адаптера.
	r.With(authSvc.Middleware, limiter.Middleware("change-password", limits.ChangePassword, time.Minute, byUser)).Post("/me/password", h.handleChangePassword)
	r.With(limiter.Middleware("email-change-confirm", limits.EmailChangeConfirm, time.Minute, ratelimit.ByIP)).Post("/auth/email-change/confirm", h.handleConfirmEmailChange)

	// Безопасность аккаунта: смена почты, сессии, удаление.
	r.With(authSvc.Middleware, limiter.Middleware("email-change-request", limits.EmailChangeRequest, time.Minute, byUser)).Post("/me/email", h.handleRequestEmailChange)
	r.With(authSvc.Middleware).Get("/me/email-change", h.handlePendingEmailChange)
	r.With(authSvc.Middleware).Delete("/me/email-change", h.handleCancelEmailChange)
	r.With(authSvc.Middleware).Get("/me/sessions", h.handleListSessions)
	r.With(authSvc.Middleware, limiter.Middleware("sessions-revoke", limits.SessionsRevoke, time.Minute, byUser)).Delete("/me/sessions/{id}", h.handleRevokeSession)
	r.With(authSvc.Middleware, limiter.Middleware("sessions-revoke", limits.SessionsRevoke, time.Minute, byUser)).Post("/me/sessions/revoke-others", h.handleRevokeOtherSessions)
	r.With(authSvc.Middleware, limiter.Middleware("terminal-ticket", limits.TerminalTicket, time.Minute, byUser)).Post("/me/terminal-ticket", h.handleTerminalTicket)
	r.With(authSvc.Middleware, limiter.Middleware("delete-account", limits.DeleteAccount, time.Minute, byUser)).Delete("/me", h.handleDeleteAccount)

	r.With(authSvc.Middleware, limiter.Middleware("verify-email-request", limits.VerifyEmailRequest, time.Minute, byUser)).Post("/auth/verify-email/request", h.handleRequestEmailVerification)
}

type handler struct {
	auth          *auth.Service
	usersCommand  UsersCommand
	usersQuery    UsersQuery
	passwordReset *passwordreset.Service
	emailVerify   *emailverify.Service
	emailChange   *emailchange.Service
	mailer        mailer.Mailer
	webPublicURL  string
}

type registerRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
	// Nickname — второй логин; пустой — сгенерировать из email.
	Nickname string `json:"nickname"`
	// FirstName/LastName — обязательны.
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name"`
}

// handleRegister — единственный публичный, создающий данные эндпоинт вне
// authSvc.Middleware (см. RegisterRoutes — лимит по IP). Хеширует пароль
// bcrypt'ом и создаёт пользователя сразу с ролью student — апгрейд роли
// (teacher/admin) делает админ через PATCH /admin/users/{id}/role. После
// создания best-effort шлёт письмо подтверждения почты: его сбой
// регистрацию не роняет.
func (h *handler) handleRegister(w http.ResponseWriter, r *http.Request) {
	var req registerRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, apperr.Invalid("невалидный JSON"))
		return
	}

	req.Email = strings.TrimSpace(req.Email)
	if req.Email == "" || !strings.Contains(req.Email, "@") {
		httpx.WriteError(w, apperr.Invalid("укажите корректный email"))
		return
	}
	if err := usersdomain.ValidateNewPassword(req.Password); err != nil {
		httpx.WriteError(w, err)
		return
	}

	passwordHash, err := usersdomain.HashPassword(req.Password)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}

	u, err := h.usersCommand.Create(r.Context(), req.Email, passwordHash, usersdomain.RoleStudent, req.Nickname, req.FirstName, req.LastName)
	if err != nil {
		if errors.Is(err, usersport.ErrEmailExists) {
			httpx.WriteError(w, apperr.Conflict("аккаунт с таким email уже существует"))
			return
		}
		if errors.Is(err, usersport.ErrNicknameExists) {
			httpx.WriteError(w, apperr.Conflict("этот никнейм уже занят"))
			return
		}
		httpx.WriteError(w, err)
		return
	}
	if err := h.sendVerificationEmail(r.Context(), u.ID(), u.Email()); err != nil {
		log.Printf("письмо подтверждения почты пользователю %d: %v", u.ID(), err)
	}
	httpx.WriteJSON(w, http.StatusCreated, map[string]string{"status": "ok"})
}

// loginRequest — Login принимает email или ник; Email — прежнее имя поля,
// читается, если Login пуст (старые клиенты).
type loginRequest struct {
	Login    string `json:"login"`
	Email    string `json:"email"`
	Password string `json:"password"`
}

type loginResponse struct {
	AccessToken  string   `json:"access_token"`
	RefreshToken string   `json:"refresh_token"`
	ExpiresAt    int64    `json:"expires_at"`
	Roles        []string `json:"roles"`
}

// handleLogin проверяет bcrypt-хеш пароля и выпускает пару access/refresh-
// токенов. Причину отказа (не тот email или не тот пароль) намеренно не
// различаем в ответе — не подсказывать злоумышленнику, какая часть пары
// верна.
// touchLastSeen — best-effort: неудача не должна ронять вход/рефреш, только
// логируется. Троттлинг — в самом запросе репозитория (см. users, Touch).
func (h *handler) touchLastSeen(ctx context.Context, userID int64) {
	if err := h.usersCommand.Touch(ctx, userID); err != nil {
		log.Printf("отметка last_seen_at пользователя %d: %v", userID, err)
	}
}

func (h *handler) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, apperr.Invalid("невалидный JSON"))
		return
	}

	login := strings.TrimSpace(req.Login)
	if login == "" {
		login = strings.TrimSpace(req.Email)
	}
	if wait := h.auth.LoginRetryAfter(r.Context(), login); wait > 0 {
		secs := int(math.Ceil(wait.Seconds()))
		w.Header().Set("Retry-After", strconv.Itoa(secs))
		httpx.WriteJSONError(w, http.StatusTooManyRequests, fmt.Sprintf("слишком много неудачных попыток входа, повторите через %d с", secs))
		return
	}
	u, err := h.usersQuery.GetByLogin(r.Context(), login)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if u == nil || !u.PasswordMatches(req.Password) {
		h.auth.RecordLoginFailure(r.Context(), login)
		httpx.WriteError(w, apperr.Invalid("неверный логин или пароль"))
		return
	}
	h.auth.ResetLoginFailures(r.Context(), login)
	// Блокировка — после проверки пароля: чужому адресу не раскрываем, что
	// аккаунт существует и заблокирован.
	if u.Blocked() {
		httpx.WriteError(w, blockedError(u))
		return
	}

	resp, err := h.issuePair(r.Context(), u, sessionMetaOf(r))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.touchLastSeen(r.Context(), u.ID())

	httpx.WriteJSON(w, http.StatusOK, resp)
}

type refreshRequest struct {
	RefreshToken string `json:"refresh_token"`
}

// handleRefresh гасит предъявленный refresh-токен (одноразовый, см.
// internal/auth.RotateRefreshToken) и выдаёт новую пару — ротация
// ограничивает окно повторного использования украденного токена. Повтор
// того же токена в коротком окне (параллельные запросы одной сессии)
// получает тот же новый refresh-токен, а не отказ и выход из сессии.
func (h *handler) handleRefresh(w http.ResponseWriter, r *http.Request) {
	var req refreshRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, apperr.Invalid("невалидный JSON"))
		return
	}
	if req.RefreshToken == "" {
		httpx.WriteError(w, apperr.Invalid("refresh_token обязателен"))
		return
	}

	userID, refreshToken, err := h.auth.RotateRefreshToken(r.Context(), req.RefreshToken)
	if err != nil {
		if errors.Is(err, auth.ErrInvalidRefreshToken) {
			httpx.WriteError(w, apperr.Invalid(err.Error()))
			return
		}
		httpx.WriteError(w, err)
		return
	}

	u, err := h.usersQuery.GetByID(r.Context(), userID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if u == nil {
		httpx.WriteError(w, apperr.NotFound("пользователь не найден"))
		return
	}
	if u.Blocked() {
		// Сессия заблокированного не продлевается: токен отзываем сразу.
		_ = h.auth.RevokeUserRefreshTokens(r.Context(), u.ID())
		httpx.WriteError(w, blockedError(u))
		return
	}

	resp, err := h.accessResponse(u, refreshToken)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.touchLastSeen(r.Context(), u.ID())

	httpx.WriteJSON(w, http.StatusOK, resp)
}

type logoutRequest struct {
	RefreshToken string `json:"refresh_token"`
}

// handleLogout отзывает refresh-токен — разлогин должен инвалидировать его
// сразу, а не оставлять рабочим до истечения TTL.
func (h *handler) handleLogout(w http.ResponseWriter, r *http.Request) {
	var req logoutRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, apperr.Invalid("невалидный JSON"))
		return
	}
	if req.RefreshToken != "" {
		if err := h.auth.RevokeRefreshToken(r.Context(), req.RefreshToken); err != nil {
			httpx.WriteError(w, err)
			return
		}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

type forgotPasswordRequest struct {
	Email string `json:"email"`
}

// handleForgotPassword всегда отвечает 200, есть такой email или нет —
// иначе по разнице ответов можно перебором узнать, какие email
// зарегистрированы (user enumeration). Письмо реально уходит только если
// пользователь существует.
func (h *handler) handleForgotPassword(w http.ResponseWriter, r *http.Request) {
	var req forgotPasswordRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, apperr.Invalid("невалидный JSON"))
		return
	}
	req.Email = strings.TrimSpace(req.Email)
	if req.Email == "" || !strings.Contains(req.Email, "@") {
		httpx.WriteError(w, apperr.Invalid("укажите корректный email"))
		return
	}

	user, err := h.usersQuery.GetByEmail(r.Context(), req.Email)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if user != nil {
		if err := h.sendPasswordResetEmail(r.Context(), user.ID(), req.Email); err != nil {
			httpx.WriteError(w, err)
			return
		}
	}

	httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// sendPasswordResetEmail выписывает токен и шлёт письмо со ссылкой. SMTP не
// настроен — не повод падать (тот же приём, что и invite-письма): молча
// логируем и продолжаем, ответ пользователю всё равно должен быть
// нейтральным "ok".
func (h *handler) sendPasswordResetEmail(ctx context.Context, userID int64, email string) error {
	token, err := h.passwordReset.Issue(ctx, userID)
	if err != nil {
		return err
	}

	link := fmt.Sprintf("%s/reset-password?token=%s", h.webPublicURL, token)
	subject, msg := mailer.PasswordReset(link)

	if err := h.mailer.Send(ctx, email, subject, msg); err != nil {
		if errors.Is(err, mailer.ErrNotConfigured) {
			log.Printf("SMTP не настроен — письмо восстановления пароля (%s) не отправлено", email)
			return nil
		}
		return err
	}
	return nil
}

type resetPasswordRequest struct {
	Token    string `json:"token"`
	Password string `json:"password"`
}

// handleResetPassword гасит токен (одноразово, см. internal/passwordreset)
// и задаёт новый пароль напрямую в БД (bcrypt-хеш, см. internal/users) —
// без внешнего IdP это просто UPDATE, а не отдельный сетевой вызов — и
// отзывает все refresh-токены пользователя.
func (h *handler) handleResetPassword(w http.ResponseWriter, r *http.Request) {
	var req resetPasswordRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, apperr.Invalid("невалидный JSON"))
		return
	}
	if req.Token == "" {
		httpx.WriteError(w, apperr.Invalid("токен обязателен"))
		return
	}
	if err := usersdomain.ValidateNewPassword(req.Password); err != nil {
		httpx.WriteError(w, err)
		return
	}

	userID, err := h.passwordReset.Consume(r.Context(), req.Token)
	if err != nil {
		if errors.Is(err, passwordreset.ErrInvalidOrExpired) {
			httpx.WriteError(w, apperr.Invalid(err.Error()))
			return
		}
		httpx.WriteError(w, err)
		return
	}

	passwordHash, err := usersdomain.HashPassword(req.Password)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if err := h.usersCommand.SetPassword(r.Context(), userID, passwordHash); err != nil {
		httpx.WriteError(w, err)
		return
	}
	// Сброс по ссылке — обычно «пароль утёк или забыт»: все прежние сессии
	// гасим так же, как при смене из профиля. Сбой отзыва пароль не откатывает.
	if err := h.auth.RevokeUserRefreshTokens(r.Context(), userID); err != nil {
		log.Printf("отзыв refresh-токенов после сброса пароля пользователя %d: %v", userID, err)
	}

	httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// blockedError — ответ входа/обновления сессии заблокированному аккаунту.
func blockedError(u *usersdomain.User) error {
	msg := "аккаунт заблокирован администратором"
	if r := u.BlockedReason(); r != "" {
		msg += ": " + r
	}
	return apperr.Forbidden(msg)
}
