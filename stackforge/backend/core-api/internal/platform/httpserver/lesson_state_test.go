package httpserver

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/go-chi/chi/v5"

	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/auth"
	lessonsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/lessons/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/composition/bridge"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db/dbtest"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/hiddentasks"
)

// Урок-черновик и его задачи видит только админ: нет в оглавлении, «всего
// задач», списке задач курса, по прямой ссылке на урок и задачу, в витрине и
// в прогрессе (список задач, по которым считается прогресс записанных).
// Публикация возвращает всё студентам.
func TestDraftLessonIsHiddenFromStudents(t *testing.T) {
	svc, pool := opsServices(t)
	s := opsSeed{t: t, pool: pool, ctx: context.Background()}
	ctx := context.Background()

	course := dbtest.Course(t, pool)
	newLesson := func(slug string, state lessonsdomain.State) int64 {
		l, err := svc.Lessons.Command.Create(ctx, course, lessonsdomain.Draft{Slug: slug, Title: "Урок " + slug, Theory: "теория " + slug, State: state})
		if err != nil {
			t.Fatal(err)
		}
		return l.ID()
	}
	newTask := func(slug string, lesson int64) int64 {
		id := s.id(`INSERT INTO core.tasks (type, slug, title, description, difficulty, language_id, kyu_tier, verified_at, course_id, lesson_id)
			VALUES ('code_judge', $1, $2, 'условие', 'easy', 71, 10, now(), $3, $4) RETURNING id`, slug, "Задача "+slug, course, lesson)
		s.cleanup("tasks", id)
		return id
	}
	open, draft := newLesson("open", lessonsdomain.StatePublished), newLesson("draft", lessonsdomain.StateDraft)
	openTask, draftTask := newTask("open-task", open), newTask("draft-task", draft)

	student, admin := s.user(nil), s.user(nil)
	s.exec(`UPDATE core.users SET role = 'admin' WHERE id = $1`, admin)
	s.exec(`INSERT INTO core.enrollments (user_id, course_id) VALUES ($1, $2)`, student, course)

	authSvc := auth.NewService("test-secret", nil)
	studentTok, _, _ := authSvc.IssueAccessToken(student, "s@example.com", true, "student")
	adminTok, _, _ := authSvc.IssueAccessToken(admin, "a@example.com", true, "admin")

	access := courseAccess{
		courses: svc.Courses.Query, enrollment: svc.Enrollment.Query, lessons: svc.Lessons.Query, tasks: svc.Tasks.Query,
		hidden: hiddentasks.Finder{Lessons: svc.Lessons.Query, Tasks: svc.Tasks.Query},
	}
	r := chi.NewRouter()
	r.Use(authSvc.Middleware)
	r.Use(access.gate)
	svc.Tasks.RegisterRoutes(r, func(next http.Handler) http.Handler { return next })
	r.Get("/courses/{id}/lessons", handleListLessonsByCourse(svc.Lessons.Query, svc.Tasks.Query, svc.Submissions.Query, svc.Groups.Query, access))
	r.Get("/lessons/{id}", handleGetLesson(svc.Lessons.Query, svc.Tasks.Query))
	r.Get("/courses/catalog", handleCourseCatalog(svc.Courses.Query, svc.Enrollment.Query, svc.Lessons.Query, svc.Tasks.Query, svc.Submissions.Query, access.hidden, svc.Reviews.Query, svc.Orders.Enabled()))

	get := func(token, path string) (int, []byte) {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec.Code, rec.Body.Bytes()
	}
	id := func(n int64) string { return strconv.FormatInt(n, 10) }

	type toc struct {
		Total   int `json:"course_tasks_total"`
		Lessons []struct {
			ID    int64  `json:"id"`
			State string `json:"state"`
		} `json:"lessons"`
	}
	readTOC := func(token string) toc {
		t.Helper()
		code, body := get(token, "/courses/"+id(course)+"/lessons")
		var out toc
		if code != http.StatusOK || json.Unmarshal(body, &out) != nil {
			t.Fatalf("оглавление: код %d, %s", code, body)
		}
		return out
	}
	readTaskIDs := func(token string) []int64 {
		t.Helper()
		code, body := get(token, "/courses/"+id(course)+"/tasks")
		var list []struct {
			ID int64 `json:"id"`
		}
		if code != http.StatusOK || json.Unmarshal(body, &list) != nil {
			t.Fatalf("задачи курса: код %d, %s", code, body)
		}
		ids := make([]int64, len(list))
		for i, x := range list {
			ids[i] = x.ID
		}
		return ids
	}
	catalogCounts := func(token string) (lessons, tasks int) {
		t.Helper()
		code, body := get(token, "/courses/catalog")
		var items []struct {
			ID           int64 `json:"id"`
			LessonsCount int   `json:"lessons_count"`
			TasksCount   int   `json:"tasks_count"`
		}
		if code != http.StatusOK || json.Unmarshal(body, &items) != nil {
			t.Fatalf("витрина: код %d, %s", code, body)
		}
		for _, it := range items {
			if it.ID == course {
				return it.LessonsCount, it.TasksCount
			}
		}
		t.Fatal("курса нет в витрине")
		return 0, 0
	}

	// Студент: один урок, одна задача, черновик закрыт.
	if got := readTOC(studentTok); len(got.Lessons) != 1 || got.Lessons[0].ID != open || got.Total != 1 {
		t.Fatalf("оглавление студента: %+v", got)
	}
	if code, _ := get(studentTok, "/lessons/"+id(draft)); code != http.StatusNotFound {
		t.Fatalf("урок-черновик студенту: код %d, ожидали 404", code)
	}
	if code, _ := get(studentTok, "/lessons/"+id(open)); code != http.StatusOK {
		t.Fatalf("опубликованный урок студенту: код %d", code)
	}
	if code, _ := get(studentTok, "/tasks/"+id(draftTask)); code != http.StatusNotFound {
		t.Fatalf("задача из черновика студенту: код %d, ожидали 404", code)
	}
	if code, _ := get(studentTok, "/tasks/"+id(openTask)); code != http.StatusOK {
		t.Fatalf("задача опубликованного урока студенту: код %d", code)
	}
	if ids := readTaskIDs(studentTok); len(ids) != 1 || ids[0] != openTask {
		t.Fatalf("задачи курса у студента: %v", ids)
	}
	if l, tk := catalogCounts(studentTok); l != 1 || tk != 1 {
		t.Fatalf("витрина у студента: %d уроков, %d задач", l, tk)
	}

	// Прогресс считается по видимым задачам.
	progressTasks := bridge.NewSubmissionsTasks(svc.Tasks.Query, access.hidden)
	if ids, err := progressTasks.ListTaskIDsByCourse(ctx, course); err != nil || len(ids) != 1 || ids[0] != openTask {
		t.Fatalf("задачи прогресса: %v, %v", ids, err)
	}
	if all, err := access.hidden.All(ctx); err != nil || len(all) == 0 {
		t.Fatalf("hiddentasks.All: %v, %v", all, err)
	}

	// Админ видит всё и состояние урока.
	got := readTOC(adminTok)
	if len(got.Lessons) != 2 || got.Total != 2 || got.Lessons[1].State != "draft" {
		t.Fatalf("оглавление админа: %+v", got)
	}
	if code, _ := get(adminTok, "/lessons/"+id(draft)); code != http.StatusOK {
		t.Fatalf("урок-черновик админу: код %d", code)
	}
	if code, _ := get(adminTok, "/tasks/"+id(draftTask)); code != http.StatusOK {
		t.Fatalf("задача из черновика админу: код %d", code)
	}
	if ids := readTaskIDs(adminTok); len(ids) != 2 {
		t.Fatalf("задачи курса у админа: %v", ids)
	}

	// Публикация открывает урок студентам и возвращает задачу в прогресс.
	if _, err := svc.Lessons.Command.Publish(ctx, draft); err != nil {
		t.Fatal(err)
	}
	if got := readTOC(studentTok); len(got.Lessons) != 2 || got.Total != 2 {
		t.Fatalf("оглавление после публикации: %+v", got)
	}
	if code, _ := get(studentTok, "/tasks/"+id(draftTask)); code != http.StatusOK {
		t.Fatalf("задача после публикации: код %d", code)
	}
	if ids, _ := progressTasks.ListTaskIDsByCourse(ctx, course); len(ids) != 2 {
		t.Fatalf("задачи прогресса после публикации: %v", ids)
	}
	// И обратно: снятие с публикации прячет снова.
	if _, err := svc.Lessons.Command.Unpublish(ctx, draft); err != nil {
		t.Fatal(err)
	}
	if code, _ := get(studentTok, "/lessons/"+id(draft)); code != http.StatusNotFound {
		t.Fatalf("после снятия с публикации: код %d, ожидали 404", code)
	}
}
