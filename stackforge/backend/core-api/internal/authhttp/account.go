package authhttp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"

	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/auth"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/emailverify"
	usersdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/users/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/httpx"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/mailer"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/ratelimit"
)

// byUser — ключ лимита по id пользователя из токена; на маршрутах ниже
// стоит после authSvc.Middleware, поэтому claims уже в контексте.
func byUser(r *http.Request) string {
	claims, ok := auth.ClaimsFromContext(r.Context())
	if !ok {
		return ratelimit.ByIP(r)
	}
	return "user:" + claims.Subject
}

type changePasswordRequest struct {
	CurrentPassword string `json:"current_password"`
	NewPassword     string `json:"new_password"`
}

// handleChangePassword — POST /me/password. Сверяет текущий пароль и
// задаёт новый (правила — users/domain), затем отзывает ВСЕ refresh-токены
// пользователя и выдаёт текущей сессии новую пару: остальные сессии вылетят
// на вход при следующем обновлении access-токена (≤15 минут — access-токены
// самоподписанные, до истечения их не отозвать), а эта продолжит работать.
// Ответ — та же пара, что и у /auth/login.
func (h *handler) handleChangePassword(w http.ResponseWriter, r *http.Request) {
	userID, err := auth.CurrentUserID(r.Context())
	if err != nil {
		httpx.WriteJSONError(w, http.StatusUnauthorized, "нет claims в контексте")
		return
	}
	var req changePasswordRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, apperr.Invalid("невалидный JSON"))
		return
	}
	if req.CurrentPassword == "" {
		httpx.WriteError(w, apperr.Invalid("укажите текущий пароль"))
		return
	}

	if err := h.usersCommand.ChangePassword(r.Context(), userID, req.CurrentPassword, req.NewPassword); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if err := h.auth.RevokeUserRefreshTokens(r.Context(), userID); err != nil {
		// Пароль уже сменён — отказ отзыва не откатывает его, только
		// логируется: старые сессии доживут до TTL своих refresh-токенов.
		log.Printf("отзыв refresh-токенов после смены пароля пользователя %d: %v", userID, err)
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
	resp, err := h.issuePair(r.Context(), u, sessionMetaOf(r))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, resp)
}

// issuePair выпускает пару access/refresh для пользователя — общий шаг
// входа, обновления и смены пароля.
func (h *handler) issuePair(ctx context.Context, u *usersdomain.User, meta auth.SessionMeta) (loginResponse, error) {
	refreshToken, err := h.auth.StartSession(ctx, u.ID(), meta)
	if err != nil {
		return loginResponse{}, err
	}
	return h.accessResponse(u, refreshToken)
}

// accessResponse — новый access-токен к уже выпущенному refresh-токену
// (вход и смена пароля выпускают его в issuePair, обновление — ротацией,
// см. handleRefresh).
func (h *handler) accessResponse(u *usersdomain.User, refreshToken string) (loginResponse, error) {
	accessToken, expiresAt, err := h.auth.IssueSessionAccessToken(u.ID(), u.Email(), u.EmailVerified(), u.Role(), auth.SessionIDOf(refreshToken))
	if err != nil {
		return loginResponse{}, err
	}
	return loginResponse{
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
		ExpiresAt:    expiresAt.Unix(),
		Roles:        []string{u.Role()},
	}, nil
}

// handleRequestEmailVerification — POST /auth/verify-email/request (под
// authSvc.Middleware): выслать письмо со ссылкой подтверждения ещё раз.
// Уже подтверждённой почте письмо не шлём. SMTP не настроен — не ошибка
// (см. sendVerificationEmail), ответ тот же.
func (h *handler) handleRequestEmailVerification(w http.ResponseWriter, r *http.Request) {
	userID, err := auth.CurrentUserID(r.Context())
	if err != nil {
		httpx.WriteJSONError(w, http.StatusUnauthorized, "нет claims в контексте")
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
	if u.EmailVerified() {
		httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "already_verified"})
		return
	}
	if err := h.sendVerificationEmail(r.Context(), u.ID(), u.Email()); err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "sent"})
}

type confirmEmailRequest struct {
	Token string `json:"token"`
}

// handleConfirmEmail — POST /auth/verify-email/confirm {token}, публичный
// (ссылку открывают и не войдя). Гасит токен и отмечает почту
// подтверждённой. Флаг email_verified в access-токене обновится при
// следующем /auth/refresh.
func (h *handler) handleConfirmEmail(w http.ResponseWriter, r *http.Request) {
	var req confirmEmailRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, apperr.Invalid("невалидный JSON"))
		return
	}
	req.Token = strings.TrimSpace(req.Token)
	if req.Token == "" {
		httpx.WriteError(w, apperr.Invalid("токен обязателен"))
		return
	}
	userID, err := h.emailVerify.Consume(r.Context(), req.Token)
	if err != nil {
		if errors.Is(err, emailverify.ErrInvalidOrExpired) {
			httpx.WriteError(w, apperr.Invalid(err.Error()))
			return
		}
		httpx.WriteError(w, err)
		return
	}
	if err := h.usersCommand.VerifyEmail(r.Context(), userID); err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// sendVerificationEmail выписывает токен и шлёт письмо со ссылкой на
// ${WEB_PUBLIC_URL}/verify-email. SMTP не настроен — только лог, как и у
// письма восстановления пароля: сервис обязан работать без почты.
func (h *handler) sendVerificationEmail(ctx context.Context, userID int64, email string) error {
	token, err := h.emailVerify.Issue(ctx, userID)
	if err != nil {
		return err
	}
	link := fmt.Sprintf("%s/verify-email?token=%s", h.webPublicURL, token)
	subject, msg := mailer.VerifyEmail(link)
	if err := h.mailer.Send(ctx, email, subject, msg); err != nil {
		if errors.Is(err, mailer.ErrNotConfigured) {
			log.Printf("SMTP не настроен — письмо подтверждения почты (%s) не отправлено", email)
			return nil
		}
		return fmt.Errorf("отправка письма подтверждения почты: %w", err)
	}
	return nil
}
