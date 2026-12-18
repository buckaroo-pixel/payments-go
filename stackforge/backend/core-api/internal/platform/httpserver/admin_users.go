package httpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/auth"
	coursesdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/courses/domain"
	enrollmentquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/enrollment/application/query"
	usershttp "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/users/adapters/in/http"
	usersdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/users/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/composition"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/httpx"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/mailer"
)

// bulkAccessMax — сколько человек за раз можно записать на курс списком.
const bulkAccessMax = 200

// registerAdminUserRoutes — действия админа над пользователем: карточка,
// блокировка, ссылка на сброс пароля, ручное подтверждение почты, запись на
// курс и снятие записи, массовая запись на курс. Составные: нужны users,
// enrollment, courses и auth (отзыв сессий при блокировке).
func registerAdminUserRoutes(r chi.Router, svc *composition.Services, authSvc *auth.Service, canManage func(http.Handler) http.Handler) {
	h := adminUsers{svc: svc, auth: authSvc}
	r.With(canManage).Get("/admin/users/{id}", h.card)
	r.With(canManage).Post("/admin/users/{id}/block", h.block)
	r.With(canManage).Delete("/admin/users/{id}/block", h.unblock)
	r.With(canManage).Post("/admin/users/{id}/password-reset", h.passwordReset)
	r.With(canManage).Post("/admin/users/{id}/verify-email", h.verifyEmail)
	r.With(canManage).Post("/admin/users/{id}/enrollments", h.enroll)
	r.With(canManage).Delete("/admin/users/{id}/enrollments/{courseID}", h.unenroll)
	r.With(canManage).Post("/admin/courses/{id}/access/bulk", h.bulkEnroll)
}

type adminUsers struct {
	svc  *composition.Services
	auth *auth.Service
}

// userCardDTO — карточка пользователя для админа: профиль + записи на курсы.
type userCardDTO struct {
	usershttp.DirectoryItemDTO
	Enrollments []enrollmentquery.ViewDTO `json:"enrollments"`
}

func (h adminUsers) loadUser(w http.ResponseWriter, r *http.Request) (*usersdomain.User, bool) {
	id, err := httpx.ParseIDParam(r)
	if err != nil {
		httpx.WriteError(w, err)
		return nil, false
	}
	u, err := h.svc.Users.Query.GetByID(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, err)
		return nil, false
	}
	if u == nil {
		httpx.WriteError(w, apperr.NotFound("пользователь не найден"))
		return nil, false
	}
	return u, true
}

func (h adminUsers) writeCard(w http.ResponseWriter, ctx context.Context, u *usersdomain.User, status int) {
	seen, err := h.svc.Users.Query.LastSeenAt(ctx, u.ID())
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	enrollments, err := h.svc.Enrollment.Query.ListByUser(ctx, u.ID())
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if enrollments == nil {
		enrollments = []enrollmentquery.ViewDTO{}
	}
	httpx.WriteJSON(w, status, userCardDTO{DirectoryItemDTO: usershttp.NewDirectoryItemDTO(u, seen), Enrollments: enrollments})
}

// card — GET /admin/users/{id}.
func (h adminUsers) card(w http.ResponseWriter, r *http.Request) {
	if u, ok := h.loadUser(w, r); ok {
		h.writeCard(w, r.Context(), u, http.StatusOK)
	}
}

// block — POST /admin/users/{id}/block {"reason"}: блокирует аккаунт и
// отзывает refresh-токены (уже выданный access-токен живёт до 15 минут).
func (h adminUsers) block(w http.ResponseWriter, r *http.Request) {
	actorID, ok := httpx.RequireCurrentUserID(w, r)
	if !ok {
		return
	}
	target, ok := h.loadUser(w, r)
	if !ok {
		return
	}
	var req struct {
		Reason string `json:"reason"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, apperr.Invalid("невалидный JSON"))
		return
	}
	u, err := h.svc.Users.Command.Block(r.Context(), actorID, target.ID(), req.Reason)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if err := h.auth.RevokeUserRefreshTokens(r.Context(), u.ID()); err != nil {
		log.Printf("отзыв сессий заблокированного пользователя %d: %v", u.ID(), err)
	}
	// Уже выданные access-токены закрывает Middleware по отметке в Redis.
	if err := h.auth.MarkBlocked(r.Context(), u.ID()); err != nil {
		log.Printf("%v", err)
	}
	log.Printf("админ %d заблокировал пользователя %d", actorID, u.ID())
	h.writeCard(w, r.Context(), u, http.StatusOK)
}

// unblock — DELETE /admin/users/{id}/block.
func (h adminUsers) unblock(w http.ResponseWriter, r *http.Request) {
	actorID, ok := httpx.RequireCurrentUserID(w, r)
	if !ok {
		return
	}
	target, ok := h.loadUser(w, r)
	if !ok {
		return
	}
	u, err := h.svc.Users.Command.Unblock(r.Context(), target.ID())
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if err := h.auth.ClearBlocked(r.Context(), u.ID()); err != nil {
		log.Printf("%v", err)
	}
	log.Printf("админ %d разблокировал пользователя %d", actorID, u.ID())
	h.writeCard(w, r.Context(), u, http.StatusOK)
}

// passwordReset — POST /admin/users/{id}/password-reset {"send_email":bool}:
// выписывает одноразовую ссылку сброса (24 часа, как у «Забыли пароль») и
// возвращает её админу — на стендах SMTP не настроен, ссылку передают
// человеку напрямую; send_email дополнительно шлёт её на почту аккаунта.
func (h adminUsers) passwordReset(w http.ResponseWriter, r *http.Request) {
	actorID, ok := httpx.RequireCurrentUserID(w, r)
	if !ok {
		return
	}
	u, ok := h.loadUser(w, r)
	if !ok {
		return
	}
	var req struct {
		SendEmail bool `json:"send_email"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req) // тело необязательно
	token, err := h.svc.PasswordReset.Issue(r.Context(), u.ID())
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	link := fmt.Sprintf("%s/reset-password?token=%s", h.svc.WebPublicURL, token)
	emailed := false
	if req.SendEmail {
		subject, msg := mailer.PasswordReset(link)
		switch err := h.svc.Mailer.Send(r.Context(), u.Email(), subject, msg); {
		case err == nil:
			emailed = true
		case errors.Is(err, mailer.ErrNotConfigured):
			log.Printf("SMTP не настроен — письмо сброса пароля (%s) не отправлено", u.Email())
		default:
			httpx.WriteError(w, err)
			return
		}
	}
	log.Printf("админ %d выписал ссылку сброса пароля пользователю %d", actorID, u.ID())
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"url": link, "emailed": emailed})
}

// verifyEmail — POST /admin/users/{id}/verify-email: ручное подтверждение
// почты (письма на стенде не ходят).
func (h adminUsers) verifyEmail(w http.ResponseWriter, r *http.Request) {
	u, ok := h.loadUser(w, r)
	if !ok {
		return
	}
	if err := h.svc.Users.Command.VerifyEmail(r.Context(), u.ID()); err != nil {
		httpx.WriteError(w, err)
		return
	}
	fresh, err := h.svc.Users.Query.GetByID(r.Context(), u.ID())
	if err != nil || fresh == nil {
		httpx.WriteError(w, errors.Join(err, apperr.NotFound("пользователь не найден")))
		return
	}
	h.writeCard(w, r.Context(), fresh, http.StatusOK)
}

// publishedCourse — курс для записи: должен существовать и не быть черновиком.
func (h adminUsers) publishedCourse(ctx context.Context, courseID int64) error {
	c, err := h.svc.Courses.Query.Get(ctx, courseID)
	if err != nil {
		return err
	}
	if c.State() == coursesdomain.StateDraft {
		return apperr.Invalid("курс ещё черновик: сначала опубликуйте его")
	}
	return nil
}

// enroll — POST /admin/users/{id}/enrollments {"course_id"}.
func (h adminUsers) enroll(w http.ResponseWriter, r *http.Request) {
	u, ok := h.loadUser(w, r)
	if !ok {
		return
	}
	var req struct {
		CourseID int64 `json:"course_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.CourseID <= 0 {
		httpx.WriteError(w, apperr.Invalid("укажите курс"))
		return
	}
	if err := h.publishedCourse(r.Context(), req.CourseID); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if _, err := h.svc.Enrollment.Command.Enroll(r.Context(), u.ID(), req.CourseID); err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.writeCard(w, r.Context(), u, http.StatusOK)
}

// unenroll — DELETE /admin/users/{id}/enrollments/{courseID}.
func (h adminUsers) unenroll(w http.ResponseWriter, r *http.Request) {
	u, ok := h.loadUser(w, r)
	if !ok {
		return
	}
	courseID, err := strconv.ParseInt(chi.URLParam(r, "courseID"), 10, 64)
	if err != nil || courseID <= 0 {
		httpx.WriteError(w, apperr.Invalid("невалидный id курса"))
		return
	}
	if err := h.svc.Enrollment.Command.Unenroll(r.Context(), u.ID(), courseID); err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.writeCard(w, r.Context(), u, http.StatusOK)
}

// bulkAccessResult — итог массовой записи: кто записан (или уже был
// записан), кого не нашли, на ком сорвалось.
type bulkAccessResult struct {
	Enrolled []string `json:"enrolled"`
	NotFound []string `json:"not_found"`
	Failed   []string `json:"failed"`
}

// bulkEnroll — POST /admin/courses/{id}/access/bulk {"logins":["ник|почта",…]}:
// записывает на курс список людей. Ошибка по одному не останавливает остальных.
func (h adminUsers) bulkEnroll(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	courseID, err := httpx.ParseIDParam(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var req struct {
		Logins []string `json:"logins"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, apperr.Invalid("невалидный JSON"))
		return
	}
	logins := make([]string, 0, len(req.Logins))
	seen := map[string]bool{}
	for _, l := range req.Logins {
		if l = strings.TrimSpace(l); l != "" && !seen[strings.ToLower(l)] {
			seen[strings.ToLower(l)] = true
			logins = append(logins, l)
		}
	}
	switch {
	case len(logins) == 0:
		httpx.WriteError(w, apperr.Invalid("укажите хотя бы один ник или почту"))
		return
	case len(logins) > bulkAccessMax:
		httpx.WriteError(w, apperr.Invalid(fmt.Sprintf("за раз — не больше %d человек", bulkAccessMax)))
		return
	}
	if err := h.publishedCourse(ctx, courseID); err != nil {
		httpx.WriteError(w, err)
		return
	}
	res := bulkAccessResult{Enrolled: []string{}, NotFound: []string{}, Failed: []string{}}
	for _, login := range logins {
		u, err := h.svc.Users.Query.GetByLogin(ctx, login)
		switch {
		case err != nil:
			res.Failed = append(res.Failed, login)
		case u == nil:
			res.NotFound = append(res.NotFound, login)
		default:
			if _, err := h.svc.Enrollment.Command.Enroll(ctx, u.ID(), courseID); err != nil {
				res.Failed = append(res.Failed, login)
			} else {
				res.Enrolled = append(res.Enrolled, login)
			}
		}
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}
