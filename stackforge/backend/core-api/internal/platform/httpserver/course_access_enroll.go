package httpserver

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	coursesdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/courses/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/composition"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/httpx"
)

// Режимы записи на курс в витрине (courseCatalogItemDTO.EnrollMode): сервер
// считает, что студент может сделать с курсом, фронт рисует действие.
const (
	enrollEnrolled = "enrolled" // уже записан
	enrollOpen     = "open"     // бесплатный платформенный курс: запись одной кнопкой
	enrollBuy      = "buy"      // платный платформенный курс, приём оплаты подключён: можно купить
	enrollPaid     = "paid"     // платный платформенный курс без приёма оплаты: доступ выдаёт администратор
	enrollInvite   = "invite"   // курс вуза: по приглашению преподавателя
	enrollClosed   = "closed"   // курс в архиве: новых записей нет
)

// enrollMode — что зритель может сделать с курсом.
func enrollMode(c *coursesdomain.Course, enrolled, paymentsEnabled bool) string {
	switch {
	case enrolled:
		return enrollEnrolled
	case c.State() != coursesdomain.StateLive:
		return enrollClosed
	case c.Platform() && c.Free():
		return enrollOpen
	case c.Platform() && paymentsEnabled:
		return enrollBuy
	case c.Platform():
		return enrollPaid
	default:
		return enrollInvite
	}
}

// registerCourseEnrollRoutes монтирует запись на платформенный курс и выдачу
// доступа администратором. Составные: нужны courses (кто и что продаётся),
// enrollment (запись) и users (поиск человека по нику/почте).
func registerCourseEnrollRoutes(r chi.Router, svc *composition.Services, canManage func(http.Handler) http.Handler) {
	r.Post("/courses/{id}/enroll", handleSelfEnroll(svc))
	r.With(canManage).Post("/admin/courses/{id}/access", handleGrantAccess(svc))
}

// handleSelfEnroll — POST /courses/{id}/enroll: запись текущего пользователя
// на бесплатный платформенный курс. Курс вуза записывает по приглашению,
// платный — выдачей доступа (платежей пока нет). Повтор — не ошибка (запись
// уже есть).
func handleSelfEnroll(svc *composition.Services) http.HandlerFunc {
	paymentsEnabled := svc.Orders.Enabled()
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		courseID, err := httpx.ParseIDParam(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		userID, ok := httpx.RequireCurrentUserID(w, r)
		if !ok {
			return
		}
		c, err := svc.Courses.Query.Get(ctx, courseID)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		// Черновик студенту не виден вовсе — как и в остальных местах.
		if c.State() == coursesdomain.StateDraft && !isAdminCtx(ctx) {
			httpx.WriteError(w, apperr.NotFound("курс не найден"))
			return
		}
		enrolled, err := svc.Enrollment.Query.Enrolled(ctx, userID, courseID)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		switch enrollMode(c, enrolled, paymentsEnabled) {
		case enrollEnrolled, enrollOpen:
		case enrollBuy:
			httpx.WriteError(w, apperr.Forbidden("курс платный: оформите покупку"))
			return
		case enrollPaid:
			httpx.WriteError(w, apperr.Forbidden("курс платный: доступ выдаёт администратор"))
			return
		case enrollClosed:
			httpx.WriteError(w, apperr.Invalid("курс закрыт для новых записей"))
			return
		default:
			httpx.WriteError(w, apperr.Forbidden("на курс вуза записывает преподаватель — по приглашению"))
			return
		}
		if _, err := svc.Enrollment.Command.Enroll(ctx, userID, courseID); err != nil {
			httpx.WriteError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// grantAccessRequest — кому выдать доступ: ник или почта.
type grantAccessRequest struct {
	Login string `json:"login"`
}

// handleGrantAccess — POST /admin/courses/{id}/access {"login": "ник или почта"}:
// администратор записывает человека на курс (платный платформенный — после
// оплаты вне платформы, вузовский — без приглашения). Повтор — не ошибка.
func handleGrantAccess(svc *composition.Services) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		courseID, err := httpx.ParseIDParam(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		var req grantAccessRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			httpx.WriteError(w, apperr.Invalid("невалидный JSON"))
			return
		}
		login := strings.TrimSpace(req.Login)
		if login == "" {
			httpx.WriteError(w, apperr.Invalid("укажите ник или почту"))
			return
		}
		c, err := svc.Courses.Query.Get(ctx, courseID)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		if c.State() == coursesdomain.StateDraft {
			httpx.WriteError(w, apperr.Invalid("курс ещё черновик: сначала опубликуйте его"))
			return
		}
		u, err := svc.Users.Query.GetByLogin(ctx, login)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		if u == nil {
			httpx.WriteError(w, apperr.NotFound("пользователь не найден"))
			return
		}
		if _, err := svc.Enrollment.Command.Enroll(ctx, u.ID(), courseID); err != nil {
			httpx.WriteError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}
