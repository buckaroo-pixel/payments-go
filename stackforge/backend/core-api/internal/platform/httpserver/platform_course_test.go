package httpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/go-chi/chi/v5"

	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/auth"
	coursesdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/courses/domain"
	tasksdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/tasks/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db/dbtest"
)

// Платформенный курс (для самостоятельного обучения): цена только у него,
// аудиторию после публикации не меняют; запись — бесплатный сам, платный
// выдаёт админ, курс вуза — по приглашению; у него нет потоков и ручной проверки.
func TestPlatformCourseRules(t *testing.T) {
	svc, pool := opsServices(t)
	s := opsSeed{t: t, pool: pool, ctx: context.Background()}
	ctx := context.Background()

	create := func(offer coursesdomain.Offer) (*coursesdomain.Course, error) {
		c, err := svc.Courses.Command.Create(ctx, dbtest.Unique("plat"), "Курс", "", nil, "code_judge", offer)
		if c != nil {
			s.cleanup("courses", c.ID())
		}
		return c, err
	}

	// Цена — только у платформенного; границы цены.
	if _, err := create(coursesdomain.Offer{PriceRub: 100}); err == nil {
		t.Fatal("цена у вузовского курса должна отклоняться")
	}
	if _, err := create(coursesdomain.Offer{Audience: coursesdomain.AudiencePlatform, PriceRub: -1}); err == nil {
		t.Fatal("отрицательная цена должна отклоняться")
	}
	if _, err := create(coursesdomain.Offer{Audience: "other"}); err == nil {
		t.Fatal("неизвестная аудитория должна отклоняться")
	}
	free, err := create(coursesdomain.Offer{Audience: coursesdomain.AudiencePlatform})
	if err != nil {
		t.Fatal(err)
	}
	paid, err := create(coursesdomain.Offer{Audience: coursesdomain.AudiencePlatform, PriceRub: 4900})
	if err != nil {
		t.Fatal(err)
	}
	uni, err := create(coursesdomain.Offer{})
	if err != nil {
		t.Fatal(err)
	}
	if !free.Platform() || !free.Free() || paid.Free() || uni.Platform() {
		t.Fatal("аудитория и цена не сохранились в агрегате")
	}

	// Аудиторию после публикации менять нельзя, цену — можно.
	if _, err := svc.Courses.Command.Publish(ctx, paid.ID()); err != nil {
		t.Fatal(err)
	}
	university := "university"
	if _, err := svc.Courses.Command.Update(ctx, paid.ID(), "Курс", "", nil, &university, nil); err == nil {
		t.Fatal("смена аудитории опубликованного курса должна отклоняться")
	}
	newPrice := 5900
	if got, err := svc.Courses.Command.Update(ctx, paid.ID(), "Курс", "", nil, nil, &newPrice); err != nil || got.PriceRub() != 5900 {
		t.Fatalf("смена цены опубликованного курса: %v, %v", got, err)
	}
	if _, err := svc.Courses.Command.Publish(ctx, free.ID()); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Courses.Command.Publish(ctx, uni.ID()); err != nil {
		t.Fatal(err)
	}

	// Потоков и ручной проверки у платформенного курса нет.
	owner := s.user(nil)
	if _, err := svc.Groups.Command.Create(ctx, "Поток", "Вуз", "2026", free.ID(), owner); err == nil {
		t.Fatal("поток на платформенном курсе должен отклоняться")
	}
	manual := tasksdomain.CheckModeManual
	if _, err := svc.Tasks.Command.Create(ctx, free.ID(), tasksdomain.Draft{
		Slug: "m", Title: "Ручная", Difficulty: tasksdomain.DifficultyEasy, CheckMode: &manual,
	}); err == nil {
		t.Fatal("ручная проверка в платформенном курсе должна отклоняться")
	}

	// Запись по HTTP.
	student, admin := s.user(nil), s.user(nil)
	s.exec(`UPDATE core.users SET role = 'admin' WHERE id = $1`, admin)
	authSvc := auth.NewService("test-secret", nil)
	studentTok, _, _ := authSvc.IssueAccessToken(student, "s@example.com", true, "student")
	adminTok, _, _ := authSvc.IssueAccessToken(admin, "a@example.com", true, "admin")
	r := chi.NewRouter()
	r.Use(authSvc.Middleware)
	registerCourseEnrollRoutes(r, svc, func(next http.Handler) http.Handler { return next })
	post := func(token, path, body string) int {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, path, bytes.NewBufferString(body))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec.Code
	}
	id := func(c *coursesdomain.Course) string { return strconv.FormatInt(c.ID(), 10) }
	enrolled := func(c *coursesdomain.Course) bool {
		ok, err := svc.Enrollment.Query.Enrolled(ctx, student, c.ID())
		if err != nil {
			t.Fatal(err)
		}
		return ok
	}

	if code := post(studentTok, "/courses/"+id(paid)+"/enroll", ""); code != http.StatusForbidden || enrolled(paid) {
		t.Fatalf("самозапись на платный курс: код %d, записан %v", code, enrolled(paid))
	}
	if code := post(studentTok, "/courses/"+id(uni)+"/enroll", ""); code != http.StatusForbidden || enrolled(uni) {
		t.Fatalf("самозапись на курс вуза: код %d", code)
	}
	for i := 0; i < 2; i++ { // повтор не ошибка
		if code := post(studentTok, "/courses/"+id(free)+"/enroll", ""); code != http.StatusNoContent || !enrolled(free) {
			t.Fatalf("самозапись на бесплатный курс (попытка %d): код %d", i+1, code)
		}
	}
	// Выдача доступа: только админ, по нику или почте; чужой — 404.
	var nickname string
	if err := pool.QueryRow(ctx, `SELECT nickname FROM core.users WHERE id = $1`, student).Scan(&nickname); err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(map[string]string{"login": nickname})
	if code := post(adminTok, "/admin/courses/"+id(paid)+"/access", string(body)); code != http.StatusNoContent || !enrolled(paid) {
		t.Fatalf("выдача доступа на платный курс: код %d", code)
	}
	if code := post(adminTok, "/admin/courses/"+id(paid)+"/access", `{"login":"net-takogo-1"}`); code != http.StatusNotFound {
		t.Fatalf("выдача несуществующему: код %d, ожидали 404", code)
	}
}

// Курс с задачей на ручной проверке нельзя ни сделать платформенным, ни
// опубликовать платформенным: у платформенного курса преподавателя нет, сдача
// повисла бы в очереди, которую никто не видит. После перевода задачи на
// автоматическую проверку — можно.
func TestPlatformCourseRejectsExistingManualTasks(t *testing.T) {
	svc, pool := opsServices(t)
	s := opsSeed{t: t, pool: pool, ctx: context.Background()}
	ctx := context.Background()

	// Вузовский черновик с ручной задачей (ssh_sandbox, check_mode=manual).
	uni, err := svc.Courses.Command.Create(ctx, dbtest.Unique("man"), "Курс", "", nil, "ssh_sandbox", coursesdomain.Offer{})
	if err != nil {
		t.Fatal(err)
	}
	s.cleanup("courses", uni.ID())
	taskID := s.id(`INSERT INTO core.tasks (type, slug, title, description, difficulty, course_id, check_mode, sandbox_ttl_minutes)
		VALUES ('ssh_sandbox', $1, 'Ручная', 'условие', 'easy', $2, 'manual', 30) RETURNING id`, dbtest.Unique("mt"), uni.ID())
	s.cleanup("tasks", taskID)

	platform := "platform"
	if _, err := svc.Courses.Command.Update(ctx, uni.ID(), "Курс", "", nil, &platform, nil); err == nil {
		t.Fatal("перевод курса с ручной задачей в платформенный должен отклоняться")
	}
	// Курс остался вузовским.
	if c, _ := svc.Courses.Query.Get(ctx, uni.ID()); c.Platform() {
		t.Fatal("отклонённый перевод не должен менять аудиторию")
	}

	// Платформенный курс, в который ручную задачу занесли в обход правила, не публикуется.
	plat, err := svc.Courses.Command.Create(ctx, dbtest.Unique("man2"), "Платформенный", "", nil, "ssh_sandbox", coursesdomain.Offer{Audience: coursesdomain.AudiencePlatform})
	if err != nil {
		t.Fatal(err)
	}
	s.cleanup("courses", plat.ID())
	manual2 := s.id(`INSERT INTO core.tasks (type, slug, title, description, difficulty, course_id, check_mode, sandbox_ttl_minutes)
		VALUES ('ssh_sandbox', $1, 'Ручная', 'условие', 'easy', $2, 'manual', 30) RETURNING id`, dbtest.Unique("mt"), plat.ID())
	s.cleanup("tasks", manual2)
	if _, err := svc.Courses.Command.Publish(ctx, plat.ID()); err == nil {
		t.Fatal("публикация платформенного курса с ручной задачей должна отклоняться")
	}
	// Задачу перевели на автоматическую проверку — курс публикуется и переводится.
	s.exec(`UPDATE core.tasks SET check_mode = 'auto', checker_script = 'true' WHERE id = $1`, manual2)
	if _, err := svc.Courses.Command.Publish(ctx, plat.ID()); err != nil {
		t.Fatalf("публикация после перевода задачи на автопроверку: %v", err)
	}
	s.exec(`UPDATE core.tasks SET check_mode = 'auto', checker_script = 'true' WHERE id = $1`, taskID)
	if _, err := svc.Courses.Command.Update(ctx, uni.ID(), "Курс", "", nil, &platform, nil); err != nil {
		t.Fatalf("перевод курса в платформенный после автопроверки: %v", err)
	}
}
