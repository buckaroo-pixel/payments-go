package httpserver

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base32"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/composition"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/hiddentasks"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/httpx"
)

// certificateDTO — итог прохождения платформенного курса: из него фронт рисует
// страницу «Курс пройден» и печатный сертификат. Всё считает сервер.
type certificateDTO struct {
	// Number — номер сертификата: по номеру записи, стабильный.
	Number string `json:"number"`
	// VerifyURL — публичная страница проверки подлинности (по номеру); пусто, если адрес сайта не задан.
	VerifyURL   string    `json:"verify_url,omitempty"`
	StudentName string    `json:"student_name"`
	CourseID    int64     `json:"course_id"`
	CourseTitle string    `json:"course_title"`
	StartedAt   time.Time `json:"started_at"`
	CompletedAt time.Time `json:"completed_at"`
	// Days — сколько дней прошло от записи до завершения (минимум 1).
	Days         int `json:"days"`
	LessonsCount int `json:"lessons_count"`
	TasksCount   int `json:"tasks_count"`
}

func registerCertificateRoutes(r chi.Router, svc *composition.Services, hidden hiddentasks.Finder) {
	r.Get("/courses/{id}/certificate", handleCertificate(svc, hidden))
}

// registerPublicCertificateRoutes — проверка подлинности по номеру: без входа, с лимитом по IP.
func registerPublicCertificateRoutes(r chi.Router, svc *composition.Services, limit func(http.Handler) http.Handler) {
	r.With(limit).Get("/public/certificates/{number}", handlePublicCertificate(svc))
}

// certificateNumber — номер сертификата «SF-000123-K7M2QXP9»: id записи и защитный код.
// Код — первые 5 байт HMAC-SHA256 от id (8 символов base32, 40 бит) под ключом сервера:
// номер нельзя подобрать перебором id, а значит и узнать чужое имя, не имея самого
// сертификата. Номер детерминирован — печатный сертификат всегда один и тот же.
func certificateNumber(secret string, enrollmentID int64) string {
	return fmt.Sprintf("SF-%06d-%s", enrollmentID, certificateCode(secret, enrollmentID))
}

func certificateCode(secret string, enrollmentID int64) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = fmt.Fprintf(mac, "certificate:%d", enrollmentID)
	return base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(mac.Sum(nil)[:5])
}

// parseCertificateNumber разбирает номер и проверяет защитный код; регистр и пробелы
// по краям не важны (номер переписывают с бумаги).
func parseCertificateNumber(secret, number string) (int64, bool) {
	parts := strings.Split(strings.ToUpper(strings.TrimSpace(number)), "-")
	if len(parts) != 3 || parts[0] != "SF" {
		return 0, false
	}
	id, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil || id <= 0 {
		return 0, false
	}
	return id, hmac.Equal([]byte(parts[2]), []byte(certificateCode(secret, id)))
}

// publicCertificateDTO — что видит проверяющий: на кого выдан, за какой курс и когда.
// Полное имя — как напечатано в сертификате: проверяющий сверяет его с бумагой, а номер с
// защитным кодом знает только тот, кому владелец дал сертификат.
type publicCertificateDTO struct {
	Number      string    `json:"number"`
	StudentName string    `json:"student_name"`
	CourseTitle string    `json:"course_title"`
	CompletedAt time.Time `json:"completed_at"`
}

// handlePublicCertificate — GET /public/certificates/{number}: подлинность сертификата.
// Любая неудача (формат, код, нет записи, курс не пройден или не платформенный) — один и
// тот же 404, чтобы по ответу нельзя было различить «такого номера нет» и «код не подошёл».
func handlePublicCertificate(svc *composition.Services) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		notFound := apperr.NotFound("сертификат не найден")
		id, ok := parseCertificateNumber(svc.CertificateSecret, chi.URLParam(r, "number"))
		if !ok {
			httpx.WriteError(w, notFound)
			return
		}
		e, err := svc.Enrollment.Query.GetByID(ctx, id)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		if e == nil || e.CompletedAt() == nil {
			httpx.WriteError(w, notFound)
			return
		}
		c, err := svc.Courses.Query.Get(ctx, e.CourseID())
		if err != nil && !apperr.IsNotFound(err) {
			httpx.WriteError(w, err)
			return
		}
		if c == nil || !c.Platform() {
			httpx.WriteError(w, notFound)
			return
		}
		u, err := svc.Users.Query.GetByID(ctx, e.UserID())
		if err != nil && !apperr.IsNotFound(err) {
			httpx.WriteError(w, err)
			return
		}
		if u == nil {
			httpx.WriteError(w, notFound)
			return
		}
		name := strings.TrimSpace(u.FirstName() + " " + u.LastName())
		if name == "" {
			name = u.Nickname()
		}
		w.Header().Set("Cache-Control", "no-store")
		httpx.WriteJSON(w, http.StatusOK, publicCertificateDTO{
			Number: certificateNumber(svc.CertificateSecret, e.ID()), StudentName: name, CourseTitle: c.Title(), CompletedAt: *e.CompletedAt(),
		})
	}
}

// handleCertificate — GET /courses/{id}/certificate: сертификат текущего
// пользователя. Выдаётся только за платформенный курс (за вузовский аттестует
// сам вуз) и только после завершения: момент завершения запоминается один раз
// (enrollments.completed_at) и не стирается, когда в курс позже добавляют уроки.
func handleCertificate(svc *composition.Services, hidden hiddentasks.Finder) http.HandlerFunc {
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
		e, err := svc.Enrollment.Query.Get(ctx, userID, courseID)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		if !c.Platform() || e == nil || e.CompletedAt() == nil {
			httpx.WriteError(w, apperr.NotFound("сертификата нет: курс ещё не пройден"))
			return
		}
		u, err := svc.Users.Query.GetByID(ctx, userID)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		name := strings.TrimSpace(u.FirstName() + " " + u.LastName())
		if name == "" {
			name = u.Nickname()
		}

		lessons, err := svc.Lessons.Query.CountByCourses(ctx, []int64{courseID}, false)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		tasks, err := svc.Tasks.Query.CountByCourses(ctx, []int64{courseID})
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		hiddenTasks, err := hidden.ForCourse(ctx, courseID)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		days := int(e.CompletedAt().Sub(e.EnrolledAt()).Hours()/24) + 1
		number := certificateNumber(svc.CertificateSecret, e.ID())
		verifyURL := ""
		if svc.WebPublicURL != "" {
			verifyURL = strings.TrimRight(svc.WebPublicURL, "/") + "/verify/" + number
		}
		httpx.WriteJSON(w, http.StatusOK, certificateDTO{
			Number: number, VerifyURL: verifyURL, StudentName: name,
			CourseID: courseID, CourseTitle: c.Title(),
			StartedAt: e.EnrolledAt(), CompletedAt: *e.CompletedAt(), Days: max(days, 1),
			LessonsCount: lessons[courseID], TasksCount: tasks[courseID] - len(hiddenTasks),
		})
	}
}
