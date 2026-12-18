package httpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/auth"
	coursesdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/courses/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db/dbtest"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/hiddentasks"
)

// Завершение платформенного курса запоминается один раз и не стирается; по нему
// выдаётся сертификат (только за платформенный курс и только прошедшему). Отзывы:
// только платформенные курсы, только начавшим курс; один на студента (правка), сводка
// в витрине, автор и админ удаляют.
func TestCompletionCertificateAndReviews(t *testing.T) {
	svc, pool := opsServices(t)
	s := opsSeed{t: t, pool: pool, ctx: context.Background()}
	ctx := context.Background()

	newCourse := func(offer coursesdomain.Offer) *coursesdomain.Course {
		c, err := svc.Courses.Command.Create(ctx, dbtest.Unique("rv"), "Курс для проверки", "", nil, "code_judge", offer)
		if err != nil {
			t.Fatal(err)
		}
		s.cleanup("courses", c.ID())
		if _, err := svc.Courses.Command.Publish(ctx, c.ID()); err != nil {
			t.Fatal(err)
		}
		return c
	}
	platform := newCourse(coursesdomain.Offer{Audience: coursesdomain.AudiencePlatform})
	uni := newCourse(coursesdomain.Offer{})

	alice, bob, admin := s.user(nil), s.user(nil), s.user(nil)
	s.exec(`UPDATE core.users SET role = 'admin' WHERE id = $1`, admin)
	s.exec(`UPDATE core.users SET first_name = 'Алиса', last_name = 'Иванова' WHERE id = $1`, alice)
	for _, u := range []int64{alice, bob} {
		for _, c := range []*coursesdomain.Course{platform, uni} {
			if _, err := svc.Enrollment.Command.Enroll(ctx, u, c.ID()); err != nil {
				t.Fatal(err)
			}
		}
	}

	authSvc := auth.NewService("test-secret", nil)
	tok := func(id int64, role string) string {
		v, _, err := authSvc.IssueAccessToken(id, "u@example.com", true, role)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	aliceTok, bobTok, adminTok := tok(alice, "student"), tok(bob, "student"), tok(admin, "admin")
	r := chi.NewRouter()
	r.Use(authSvc.Middleware)
	svc.Reviews.RegisterRoutes(r, auth.RequireAnyRole("admin"))
	registerCertificateRoutes(r, svc, hiddentasks.Finder{Lessons: svc.Lessons.Query, Tasks: svc.Tasks.Query})
	do := func(method, token, path, body string) (int, []byte) {
		t.Helper()
		req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
		req.Header.Set("Authorization", "Bearer "+token)
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec.Code, rec.Body.Bytes()
	}
	pid, uid := strconv.FormatInt(platform.ID(), 10), strconv.FormatInt(uni.ID(), 10)

	// --- Отзывы: пока не начал курс — нельзя; вузовский курс — нельзя.
	if code, _ := do(http.MethodPut, aliceTok, "/courses/"+pid+"/review", `{"rating":5,"body":"супер"}`); code != http.StatusForbidden {
		t.Fatalf("отзыв без начала курса: код %d, ожидали 403", code)
	}
	for _, u := range []int64{alice, bob} {
		if _, err := svc.Enrollment.Command.RecomputeProgress(ctx, u, platform.ID(), 1, 4); err != nil {
			t.Fatal(err)
		}
	}
	if code, _ := do(http.MethodPut, aliceTok, "/courses/"+uid+"/review", `{"rating":5}`); code != http.StatusBadRequest {
		t.Fatalf("отзыв о вузовском курсе: код %d, ожидали 400", code)
	}
	if code, _ := do(http.MethodPut, aliceTok, "/courses/"+pid+"/review", `{"rating":6}`); code != http.StatusBadRequest {
		t.Fatalf("оценка 6: код %d, ожидали 400", code)
	}
	if code, _ := do(http.MethodPut, aliceTok, "/courses/"+pid+"/review", `{"rating":5,"body":"супер"}`); code != http.StatusOK {
		t.Fatalf("отзыв: код %d", code)
	}
	// Повтор правит тот же отзыв, а не плодит второй.
	if code, _ := do(http.MethodPut, aliceTok, "/courses/"+pid+"/review", `{"rating":4,"body":"хорошо"}`); code != http.StatusOK {
		t.Fatalf("правка отзыва: код %d", code)
	}
	if code, _ := do(http.MethodPut, bobTok, "/courses/"+pid+"/review", `{"rating":2}`); code != http.StatusOK {
		t.Fatalf("отзыв второго: код %d", code)
	}

	type list struct {
		TotalCount int `json:"total_count"`
		Items      []struct {
			UserID int64  `json:"user_id"`
			Name   string `json:"author_name"`
			Rating int    `json:"rating"`
			Body   string `json:"body"`
			Mine   bool   `json:"mine"`
		} `json:"items"`
		Summary struct {
			Count   int     `json:"count"`
			Average float64 `json:"average"`
		} `json:"summary"`
		Mine *struct {
			Rating int `json:"rating"`
		} `json:"mine"`
	}
	read := func(token string) list {
		t.Helper()
		code, body := do(http.MethodGet, token, "/courses/"+pid+"/reviews", "")
		var out list
		if code != http.StatusOK || json.Unmarshal(body, &out) != nil {
			t.Fatalf("список отзывов: код %d, %s", code, body)
		}
		return out
	}
	got := read(aliceTok)
	if got.TotalCount != 2 || got.Summary.Count != 2 || got.Summary.Average != 3 || len(got.Items) != 2 {
		t.Fatalf("список отзывов: %+v", got)
	}
	if got.Items[0].UserID != bob || got.Items[1].Name != "Алиса Иванова" || got.Items[1].Rating != 4 || !got.Items[1].Mine || got.Mine == nil || got.Mine.Rating != 4 {
		t.Fatalf("порядок, автор и «мой» отзыв: %+v", got)
	}

	// Удаление: автор — свой, админ — чужой, повтор не ошибка.
	if code, _ := do(http.MethodDelete, bobTok, "/courses/"+pid+"/reviews/"+strconv.FormatInt(alice, 10), ""); code != http.StatusForbidden {
		t.Fatalf("студент удаляет чужой отзыв: код %d, ожидали 403", code)
	}
	if code, _ := do(http.MethodDelete, adminTok, "/courses/"+pid+"/reviews/"+strconv.FormatInt(alice, 10), ""); code != http.StatusNoContent {
		t.Fatalf("админ удаляет отзыв: код %d", code)
	}
	if code, _ := do(http.MethodDelete, bobTok, "/courses/"+pid+"/review", ""); code != http.StatusNoContent {
		t.Fatalf("автор удаляет свой отзыв: код %d", code)
	}
	if code, _ := do(http.MethodDelete, bobTok, "/courses/"+pid+"/review", ""); code != http.StatusNoContent {
		t.Fatalf("повторное удаление: код %d", code)
	}
	if got := read(aliceTok); got.TotalCount != 0 || got.Summary.Count != 0 || got.Mine != nil || got.Items == nil {
		t.Fatalf("после удаления: %+v", got)
	}

	// --- Завершение и сертификат.
	if code, _ := do(http.MethodGet, aliceTok, "/courses/"+pid+"/certificate", ""); code != http.StatusNotFound {
		t.Fatalf("сертификат до завершения: код %d, ожидали 404", code)
	}
	if _, err := svc.Enrollment.Command.RecomputeProgress(ctx, alice, platform.ID(), 4, 4); err != nil {
		t.Fatal(err)
	}
	e, _ := svc.Enrollment.Query.Get(ctx, alice, platform.ID())
	if e.CompletedAt() == nil {
		t.Fatal("завершение курса не запомнилось")
	}
	first := *e.CompletedAt()
	// В курс добавили задачи — процент упал, но завершение и сертификат остались.
	if _, err := svc.Enrollment.Command.RecomputeProgress(ctx, alice, platform.ID(), 4, 8); err != nil {
		t.Fatal(err)
	}
	e, _ = svc.Enrollment.Query.Get(ctx, alice, platform.ID())
	if e.Progress().Int() != 50 || e.CompletedAt() == nil || !e.CompletedAt().Equal(first) {
		t.Fatalf("завершение должно сохраняться: прогресс %d, completedAt %v", e.Progress().Int(), e.CompletedAt())
	}
	code, body := do(http.MethodGet, aliceTok, "/courses/"+pid+"/certificate", "")
	var cert certificateDTO
	if code != http.StatusOK || json.Unmarshal(body, &cert) != nil {
		t.Fatalf("сертификат: код %d, %s", code, body)
	}
	if cert.StudentName != "Алиса Иванова" || cert.CourseTitle != "Курс для проверки" || cert.Days < 1 || cert.Number == "" {
		t.Fatalf("сертификат: %+v", cert)
	}
	if code, _ := do(http.MethodGet, bobTok, "/courses/"+pid+"/certificate", ""); code != http.StatusNotFound {
		t.Fatalf("сертификат непрошедшему: код %d", code)
	}
	// Публичная проверка: номер с защитным кодом, без входа.
	pub := chi.NewRouter()
	registerPublicCertificateRoutes(pub, svc, func(h http.Handler) http.Handler { return h })
	verify := func(number string) (int, publicCertificateDTO) {
		rec := httptest.NewRecorder()
		pub.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/public/certificates/"+number, nil))
		var d publicCertificateDTO
		_ = json.Unmarshal(rec.Body.Bytes(), &d)
		return rec.Code, d
	}
	if code, d := verify(cert.Number); code != http.StatusOK || d.StudentName != "Алиса Иванова" || d.CourseTitle != "Курс для проверки" || d.Number != cert.Number {
		t.Fatalf("проверка подлинности: код %d, %+v", code, d)
	}
	if code, _ := verify(strings.ToLower(cert.Number) + "%20"); code != http.StatusOK {
		t.Fatalf("регистр и пробелы не должны мешать: %d", code)
	}
	// Подделки: чужой код, голый id без кода, неизвестная запись, мусор — один и тот же 404.
	idPart := strings.Join(strings.Split(cert.Number, "-")[:2], "-")
	for _, bad := range []string{idPart, idPart + "-AAAAAAAA", "SF-999999-AAAAAAAA", "garbage", "SF-1-2-3"} {
		if code, _ := verify(bad); code != http.StatusNotFound {
			t.Fatalf("%q: код %d, ожидали 404", bad, code)
		}
	}
	// Номер из чужого ключа не подходит.
	other := certificateNumber("another-secret", 1)
	if code, _ := verify(other); code != http.StatusNotFound {
		t.Fatalf("номер с чужим ключом: %d", code)
	}
	// За вузовский курс сертификата нет, даже если он пройден.
	if _, err := svc.Enrollment.Command.RecomputeProgress(ctx, alice, uni.ID(), 1, 1); err != nil {
		t.Fatal(err)
	}
	if code, _ := do(http.MethodGet, aliceTok, "/courses/"+uid+"/certificate", ""); code != http.StatusNotFound {
		t.Fatalf("сертификат за вузовский курс: код %d, ожидали 404", code)
	}
}
