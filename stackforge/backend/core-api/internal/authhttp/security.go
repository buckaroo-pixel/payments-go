package authhttp

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/auth"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/emailchange"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/httpx"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/mailer"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/ratelimit"
)

// maxUserAgentLen — обрезка User-Agent при сохранении сессии: заголовок
// приходит от клиента и ложится в Redis.
const maxUserAgentLen = 300

// sessionMetaOf — адрес (после chi RealIP) и User-Agent запроса входа:
// веб-сервер Next.js пробрасывает их из браузера пользователя.
func sessionMetaOf(r *http.Request) auth.SessionMeta {
	ua := r.UserAgent()
	if len(ua) > maxUserAgentLen {
		ua = ua[:maxUserAgentLen]
	}
	return auth.SessionMeta{IP: ratelimit.ByIP(r), UserAgent: ua}
}

// deviceLabel — короткая подпись устройства из User-Agent: «Chrome · Linux».
// Грубый разбор по подстрокам: полноценный парсер UA ради списка сессий не
// нужен. Порядок проверок важен (Edge и Opera тоже называют себя Chrome,
// Chrome — Safari).
func deviceLabel(ua string) string {
	if ua == "" {
		return "Неизвестное устройство"
	}
	browser := "Браузер"
	switch {
	case strings.Contains(ua, "Edg/") || strings.Contains(ua, "EdgA/") || strings.Contains(ua, "EdgiOS/"):
		browser = "Edge"
	case strings.Contains(ua, "OPR/") || strings.Contains(ua, "Opera"):
		browser = "Opera"
	case strings.Contains(ua, "YaBrowser/"):
		browser = "Яндекс Браузер"
	case strings.Contains(ua, "Firefox/") || strings.Contains(ua, "FxiOS/"):
		browser = "Firefox"
	case strings.Contains(ua, "Chrome/") || strings.Contains(ua, "CriOS/"):
		browser = "Chrome"
	case strings.Contains(ua, "Safari/"):
		browser = "Safari"
	}
	system := ""
	switch {
	case strings.Contains(ua, "Android"):
		system = "Android"
	case strings.Contains(ua, "iPhone") || strings.Contains(ua, "iPad") || strings.Contains(ua, "iOS"):
		system = "iOS"
	case strings.Contains(ua, "Windows"):
		system = "Windows"
	case strings.Contains(ua, "Mac OS X") || strings.Contains(ua, "Macintosh"):
		system = "macOS"
	case strings.Contains(ua, "CrOS"):
		system = "ChromeOS"
	case strings.Contains(ua, "Linux") || strings.Contains(ua, "X11"):
		system = "Linux"
	}
	if system == "" {
		return browser
	}
	return browser + " · " + system
}

type sessionDTO struct {
	ID         string     `json:"id"`
	Device     string     `json:"device"`
	IP         string     `json:"ip"`
	CreatedAt  *time.Time `json:"created_at"`
	LastSeenAt *time.Time `json:"last_seen_at"`
	Current    bool       `json:"current"`
}

func timePtr(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	return &t
}

// handleListSessions — GET /me/sessions: входы пользователя на устройствах,
// текущая помечена (по sid в access-токене).
func (h *handler) handleListSessions(w http.ResponseWriter, r *http.Request) {
	userID, err := auth.CurrentUserID(r.Context())
	if err != nil {
		httpx.WriteJSONError(w, http.StatusUnauthorized, "нет claims в контексте")
		return
	}
	claims, _ := auth.ClaimsFromContext(r.Context())
	list, err := h.auth.ListSessions(r.Context(), userID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	items := make([]sessionDTO, 0, len(list))
	for _, s := range list {
		items = append(items, sessionDTO{
			ID: s.ID, Device: deviceLabel(s.UserAgent), IP: s.IP,
			CreatedAt: timePtr(s.CreatedAt), LastSeenAt: timePtr(s.LastSeen),
			Current: claims.SessionID != "" && s.ID == claims.SessionID,
		})
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

// handleRevokeSession — DELETE /me/sessions/{id}: завершить чужое устройство.
// Текущую сессию так не завершают — для неё есть обычный выход.
func (h *handler) handleRevokeSession(w http.ResponseWriter, r *http.Request) {
	userID, err := auth.CurrentUserID(r.Context())
	if err != nil {
		httpx.WriteJSONError(w, http.StatusUnauthorized, "нет claims в контексте")
		return
	}
	claims, _ := auth.ClaimsFromContext(r.Context())
	sid := chi.URLParam(r, "id")
	if sid == "" {
		httpx.WriteError(w, apperr.Invalid("не указана сессия"))
		return
	}
	if sid == claims.SessionID {
		httpx.WriteError(w, apperr.Invalid("это текущая сессия — завершите её кнопкой выхода"))
		return
	}
	ok, err := h.auth.RevokeSession(r.Context(), userID, sid)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if !ok {
		httpx.WriteError(w, apperr.NotFound("сессия не найдена или уже завершена"))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleRevokeOtherSessions — POST /me/sessions/revoke-others: «выйти на всех
// других устройствах». Нужен id текущей сессии в токене; токены, выпущенные
// до появления сессий, его не несут — тогда просим войти заново.
func (h *handler) handleRevokeOtherSessions(w http.ResponseWriter, r *http.Request) {
	userID, err := auth.CurrentUserID(r.Context())
	if err != nil {
		httpx.WriteJSONError(w, http.StatusUnauthorized, "нет claims в контексте")
		return
	}
	claims, _ := auth.ClaimsFromContext(r.Context())
	if claims.SessionID == "" {
		httpx.WriteError(w, apperr.Invalid("текущая сессия не определена — обновите страницу и повторите"))
		return
	}
	n, err := h.auth.RevokeOtherSessions(r.Context(), userID, claims.SessionID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]int{"revoked": n})
}

type requestEmailChangeRequest struct {
	NewEmail string `json:"new_email"`
	Password string `json:"password"`
}

// handleRequestEmailChange — POST /me/email: смена почты по паролю. Ссылка
// подтверждения уходит на НОВЫЙ адрес (пока по ней не перешли, почта
// прежняя), а на старый — уведомление: если смену затеял не владелец, он
// узнает. SMTP не настроен — не ошибка, как у остальных писем.
func (h *handler) handleRequestEmailChange(w http.ResponseWriter, r *http.Request) {
	userID, err := auth.CurrentUserID(r.Context())
	if err != nil {
		httpx.WriteJSONError(w, http.StatusUnauthorized, "нет claims в контексте")
		return
	}
	var req requestEmailChangeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, apperr.Invalid("невалидный JSON"))
		return
	}
	newEmail := strings.TrimSpace(req.NewEmail)
	if newEmail == "" || !strings.Contains(newEmail, "@") {
		httpx.WriteError(w, apperr.Invalid("укажите корректный email"))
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
	if strings.EqualFold(newEmail, u.Email()) {
		httpx.WriteError(w, apperr.Invalid("это уже ваша почта"))
		return
	}
	if err := h.usersCommand.ConfirmPassword(r.Context(), userID, req.Password); err != nil {
		httpx.WriteError(w, err)
		return
	}
	taken, err := h.usersQuery.GetByEmail(r.Context(), newEmail)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if taken != nil {
		httpx.WriteError(w, apperr.Conflict("эта почта уже занята другим аккаунтом"))
		return
	}

	token, err := h.emailChange.Issue(r.Context(), userID, newEmail)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	link := fmt.Sprintf("%s/confirm-email-change?token=%s", h.webPublicURL, token)
	subject, msg := mailer.ConfirmNewEmail(link)
	h.sendMail(r, newEmail, subject, msg)
	subject, msg = mailer.EmailChangeRequested(newEmail)
	h.sendMail(r, u.Email(), subject, msg)
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "sent", "pending_email": newEmail})
}

// sendMail — best-effort отправка: SMTP не настроен или упал — только лог.
func (h *handler) sendMail(r *http.Request, to, subject string, msg mailer.Message) {
	if err := h.mailer.Send(r.Context(), to, subject, msg); err != nil {
		if errors.Is(err, mailer.ErrNotConfigured) {
			log.Printf("SMTP не настроен — письмо «%s» (%s) не отправлено", subject, to)
			return
		}
		log.Printf("письмо «%s» (%s): %v", subject, to, err)
	}
}

// handlePendingEmailChange — GET /me/email-change: адрес, смена на который
// ждёт подтверждения (для настроек); pending_email пуст, если ничего не ждёт.
func (h *handler) handlePendingEmailChange(w http.ResponseWriter, r *http.Request) {
	userID, err := auth.CurrentUserID(r.Context())
	if err != nil {
		httpx.WriteJSONError(w, http.StatusUnauthorized, "нет claims в контексте")
		return
	}
	email, _, err := h.emailChange.Pending(r.Context(), userID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"pending_email": email})
}

// handleCancelEmailChange — DELETE /me/email-change: отменить ожидающую смену.
func (h *handler) handleCancelEmailChange(w http.ResponseWriter, r *http.Request) {
	userID, err := auth.CurrentUserID(r.Context())
	if err != nil {
		httpx.WriteJSONError(w, http.StatusUnauthorized, "нет claims в контексте")
		return
	}
	if err := h.emailChange.Cancel(r.Context(), userID); err != nil {
		httpx.WriteError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleConfirmEmailChange — POST /auth/email-change/confirm {token}, публичный
// (ссылку открывают в любом браузере). Гасит токен и меняет почту; прежний
// адрес получает уведомление. email и email_verified в access-токене обновятся
// при следующем /auth/refresh.
func (h *handler) handleConfirmEmailChange(w http.ResponseWriter, r *http.Request) {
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
	userID, newEmail, err := h.emailChange.Consume(r.Context(), req.Token)
	if err != nil {
		if errors.Is(err, emailchange.ErrInvalidOrExpired) {
			httpx.WriteError(w, apperr.Invalid(err.Error()))
			return
		}
		httpx.WriteError(w, err)
		return
	}
	old, err := h.usersQuery.GetByID(r.Context(), userID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if err := h.usersCommand.ChangeEmail(r.Context(), userID, newEmail); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if old != nil {
		subject, msg := mailer.EmailChanged(newEmail)
		h.sendMail(r, old.Email(), subject, msg)
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok", "email": newEmail})
}

type deleteAccountRequest struct {
	Password string `json:"password"`
}

// handleDeleteAccount — DELETE /me {password}: удаление своего аккаунта.
// Правила (пароль, последний админ, потоки) — в users.DeleteAccount; после
// удаления все сессии пользователя гасятся.
func (h *handler) handleDeleteAccount(w http.ResponseWriter, r *http.Request) {
	userID, err := auth.CurrentUserID(r.Context())
	if err != nil {
		httpx.WriteJSONError(w, http.StatusUnauthorized, "нет claims в контексте")
		return
	}
	var req deleteAccountRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, apperr.Invalid("невалидный JSON"))
		return
	}
	if req.Password == "" {
		httpx.WriteError(w, apperr.Invalid("укажите пароль"))
		return
	}
	u, err := h.usersQuery.GetByID(r.Context(), userID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if err := h.usersCommand.DeleteAccount(r.Context(), userID, req.Password); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if err := h.auth.RevokeUserRefreshTokens(r.Context(), userID); err != nil {
		log.Printf("отзыв refresh-токенов после удаления аккаунта %d: %v", userID, err)
	}
	if err := h.emailChange.Cancel(r.Context(), userID); err != nil {
		log.Printf("отмена смены почты после удаления аккаунта %d: %v", userID, err)
	}
	if u != nil {
		subject, msg := mailer.AccountDeleted()
		h.sendMail(r, u.Email(), subject, msg)
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleTerminalTicket — POST /me/terminal-ticket: одноразовый тикет на 60
// секунд для WebSocket терминала. Браузер не умеет заголовок Authorization
// при апгрейде соединения, поэтому раньше в адрес клал access-токен; теперь в
// адресе (и логах nginx) только этот тикет, бесполезный после первого
// использования.
func (h *handler) handleTerminalTicket(w http.ResponseWriter, r *http.Request) {
	userID, err := auth.CurrentUserID(r.Context())
	if err != nil {
		httpx.WriteJSONError(w, http.StatusUnauthorized, "нет claims в контексте")
		return
	}
	ticket, err := h.auth.IssueTerminalTicket(r.Context(), userID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"ticket": ticket})
}
