package httpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/auth"
	coursesdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/courses/domain"
	lessonsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/lessons/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db/dbtest"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/hiddentasks"
)

// Расписание потока вуза — подсказки, а не замки: преподаватель (владелец) задаёт
// даты открытия и сроки, чужой преподаватель не может; студент потока видит в
// оглавлении состояние уроков, студент вне потока и самостоятельный курс — нет; урок
// при этом доступен всегда; журнал помечает просрочку.
func TestGroupSchedule(t *testing.T) {
	svc, pool := opsServices(t)
	s := opsSeed{t: t, pool: pool, ctx: context.Background()}
	ctx := context.Background()

	course, err := svc.Courses.Command.Create(ctx, dbtest.Unique("sch"), "Курс вуза", "", nil, "code_judge", coursesdomain.Offer{})
	if err != nil {
		t.Fatal(err)
	}
	s.cleanup("courses", course.ID())
	if _, err := svc.Courses.Command.Publish(ctx, course.ID()); err != nil {
		t.Fatal(err)
	}
	mkLesson := func(slug string) int64 {
		l, err := svc.Lessons.Command.Create(ctx, course.ID(), lessonsdomain.Draft{Slug: slug, Title: "Урок " + slug})
		if err != nil {
			t.Fatal(err)
		}
		return l.ID()
	}
	l1, l2, l3 := mkLesson("a"), mkLesson("b"), mkLesson("c")
	task := func(slug string, lesson int64) int64 {
		id := s.id(`INSERT INTO core.tasks (type, slug, title, description, difficulty, language_id, kyu_tier, verified_at, course_id, lesson_id)
			VALUES ('code_judge', $1, $2, 'условие', 'easy', 71, 10, now(), $3, $4) RETURNING id`, slug, "Задача "+slug, course.ID(), lesson)
		s.cleanup("tasks", id)
		return id
	}
	t1, t2 := task("t1", l1), task("t2", l2) // у l3 задач нет — теория

	owner, stranger, student, outsider := s.user(nil), s.user(nil), s.user(nil), s.user(nil)
	s.exec(`UPDATE core.users SET role = 'teacher' WHERE id IN ($1, $2)`, owner, stranger)
	g, err := svc.Groups.Command.Create(ctx, "ИВТ-21", "Вуз", "осень 2026", course.ID(), owner)
	if err != nil {
		t.Fatal(err)
	}
	s.cleanup("groups", g.ID())
	if err := svc.Groups.Command.AddMember(ctx, owner, false, g.ID(), student); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Enrollment.Command.Enroll(ctx, outsider, course.ID()); err != nil {
		t.Fatal(err)
	}

	authSvc := auth.NewService("test-secret", nil)
	tok := func(id int64, role string) string {
		v, _, _ := authSvc.IssueAccessToken(id, "u@example.com", true, role)
		return v
	}
	ownerTok, strangerTok, studentTok, outsiderTok := tok(owner, "teacher"), tok(stranger, "teacher"), tok(student, "student"), tok(outsider, "student")

	access := courseAccess{
		courses: svc.Courses.Query, enrollment: svc.Enrollment.Query, lessons: svc.Lessons.Query, tasks: svc.Tasks.Query,
		hidden: hiddentasks.Finder{Lessons: svc.Lessons.Query, Tasks: svc.Tasks.Query},
	}
	r := chi.NewRouter()
	r.Use(authSvc.Middleware)
	r.Use(access.gate)
	svc.Groups.RegisterRoutes(r, auth.RequireAnyRole("admin"), auth.RequireAnyRole("teacher", "admin"))
	r.Get("/courses/{id}/lessons", handleListLessonsByCourse(svc.Lessons.Query, svc.Tasks.Query, svc.Submissions.Query, svc.Groups.Query, access))
	r.Get("/lessons/{id}", handleGetLesson(svc.Lessons.Query, svc.Tasks.Query))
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
	gid, cid := strconv.FormatInt(g.ID(), 10), strconv.FormatInt(course.ID(), 10)
	day := 24 * time.Hour
	now := time.Now().UTC()
	iso := func(d time.Duration) string { return now.Add(d).Format(time.RFC3339) }

	// Права: чужой преподаватель не видит и не правит расписание.
	if code, _ := do(http.MethodGet, strangerTok, "/groups/"+gid+"/schedule", ""); code != http.StatusForbidden {
		t.Fatalf("расписание чужого потока: код %d, ожидали 403", code)
	}
	body := func(items string) string { return `{"items":[` + items + `]}` }
	if code, _ := do(http.MethodPut, strangerTok, "/groups/"+gid+"/schedule", body(`{"lesson_id":`+strconv.FormatInt(l1, 10)+`,"due_at":"`+iso(day)+`"}`)); code != http.StatusForbidden {
		t.Fatalf("запись расписания чужим: код %d", code)
	}
	// Студент не управляет расписанием.
	if code, _ := do(http.MethodPut, studentTok, "/groups/"+gid+"/schedule", body("")); code != http.StatusForbidden {
		t.Fatalf("студент правит расписание: код %d", code)
	}

	// Проверки запроса: открытие позже срока, повтор урока, чужой урок.
	l := func(id int64) string { return strconv.FormatInt(id, 10) }
	if code, _ := do(http.MethodPut, ownerTok, "/groups/"+gid+"/schedule", body(`{"lesson_id":`+l(l1)+`,"opens_at":"`+iso(2*day)+`","due_at":"`+iso(day)+`"}`)); code != http.StatusBadRequest {
		t.Fatalf("открытие позже срока: код %d", code)
	}
	if code, _ := do(http.MethodPut, ownerTok, "/groups/"+gid+"/schedule", body(`{"lesson_id":`+l(l1)+`,"due_at":"`+iso(day)+`"},{"lesson_id":`+l(l1)+`,"due_at":"`+iso(day)+`"}`)); code != http.StatusBadRequest {
		t.Fatalf("повтор урока: код %d", code)
	}
	if code, _ := do(http.MethodPut, ownerTok, "/groups/"+gid+"/schedule", body(`{"lesson_id":999999999,"due_at":"`+iso(day)+`"}`)); code != http.StatusBadRequest {
		t.Fatalf("чужой урок: код %d", code)
	}

	// Расписание: l1 — срок прошёл (просрочен), l2 — откроется через двое суток, l3
	// (теория) — срок прошёл, но просрочить теорию нельзя.
	put := body(`{"lesson_id":` + l(l1) + `,"due_at":"` + iso(-3*day) + `"},` +
		`{"lesson_id":` + l(l2) + `,"opens_at":"` + iso(2*day) + `","due_at":"` + iso(9*day) + `"},` +
		`{"lesson_id":` + l(l3) + `,"due_at":"` + iso(-day) + `"}`)
	if code, b := do(http.MethodPut, ownerTok, "/groups/"+gid+"/schedule", put); code != http.StatusNoContent {
		t.Fatalf("запись расписания: код %d, %s", code, b)
	}
	code, b := do(http.MethodGet, ownerTok, "/groups/"+gid+"/schedule", "")
	var edit struct {
		Lessons []struct {
			OpensAt *time.Time `json:"opens_at"`
			DueAt   *time.Time `json:"due_at"`
		} `json:"lessons"`
	}
	if code != http.StatusOK || json.Unmarshal(b, &edit) != nil || len(edit.Lessons) != 3 || edit.Lessons[0].DueAt == nil || edit.Lessons[1].OpensAt == nil {
		t.Fatalf("расписание для редактора: %d %s", code, b)
	}

	// Студент потока: состояние уроков в оглавлении.
	type item struct {
		ID       int64 `json:"id"`
		Schedule *struct {
			State string `json:"state"`
		} `json:"schedule"`
	}
	read := func(token string) map[int64]string {
		t.Helper()
		code, b := do(http.MethodGet, token, "/courses/"+cid+"/lessons", "")
		var resp struct {
			Lessons []item `json:"lessons"`
		}
		if code != http.StatusOK || json.Unmarshal(b, &resp) != nil {
			t.Fatalf("оглавление: %d %s", code, b)
		}
		out := map[int64]string{}
		for _, it := range resp.Lessons {
			if it.Schedule != nil {
				out[it.ID] = it.Schedule.State
			}
		}
		return out
	}
	got := read(studentTok)
	if got[l1] != "overdue" || got[l2] != "upcoming" || got[l3] != "open" {
		t.Fatalf("состояния в оглавлении студента: %v", got)
	}
	// Урок остаётся доступным: расписание — подсказка, не замок.
	if code, _ := do(http.MethodGet, studentTok, "/lessons/"+l(l2), ""); code != http.StatusOK {
		t.Fatalf("урок до даты открытия должен быть доступен: код %d", code)
	}
	// Студент вне потока расписания не видит.
	if got := read(outsiderTok); len(got) != 0 {
		t.Fatalf("студент вне потока видит расписание: %v", got)
	}

	// Зачёт задачи l1 снимает просрочку: состояние «сдан».
	s.submission(t1, student, "passed", false, now)
	if got := read(studentTok); got[l1] != "done" {
		t.Fatalf("после зачёта: %v", got)
	}

	// Журнал: у раздела срок, у несданной задачи после срока — просрочка.
	code, b = do(http.MethodGet, ownerTok, "/groups/"+gid+"/journal", "")
	if code != http.StatusOK {
		t.Fatalf("журнал: %d %s", code, b)
	}
	var j struct {
		Sections []struct {
			Title string     `json:"title"`
			DueAt *time.Time `json:"due_at"`
		} `json:"sections"`
		Rows []struct {
			Cells []struct {
				Overdue bool `json:"overdue"`
				Late    bool `json:"late"`
			} `json:"cells"`
		} `json:"rows"`
	}
	if json.Unmarshal(b, &j) != nil || len(j.Sections) != 2 || j.Sections[0].DueAt == nil || j.Sections[1].DueAt == nil {
		t.Fatalf("срок раздела в журнале: %s", b)
	}
	_ = t2

	// Очистка: пустое расписание убирает все даты.
	if code, _ := do(http.MethodPut, ownerTok, "/groups/"+gid+"/schedule", body("")); code != http.StatusNoContent {
		t.Fatalf("очистка расписания: код %d", code)
	}
	if got := read(studentTok); len(got) != 0 {
		t.Fatalf("после очистки расписание осталось: %v", got)
	}
}
