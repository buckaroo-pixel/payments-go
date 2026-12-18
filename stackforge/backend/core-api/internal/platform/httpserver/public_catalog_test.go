package httpserver

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"

	coursesdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/courses/domain"
	lessonsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/lessons/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db/dbtest"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/hiddentasks"
)

// Публичная витрина для гостя (без токена): только живые платформенные курсы; курс
// вуза, черновик и архив не видны ни в списке, ни по ссылке. В программе —
// секции по разделам и только опубликованные уроки; в отзывах — сокращённые имена.
func TestPublicCatalog(t *testing.T) {
	svc, pool := opsServices(t)
	s := opsSeed{t: t, pool: pool, ctx: context.Background()}
	ctx := context.Background()

	mk := func(offer coursesdomain.Offer, publish, archive bool) *coursesdomain.Course {
		c, err := svc.Courses.Command.Create(ctx, dbtest.Unique("pub"), "Публичный курс", "Описание **курса**", []string{"пункт"}, "code_judge", offer)
		if err != nil {
			t.Fatal(err)
		}
		s.cleanup("courses", c.ID())
		if publish {
			if _, err := svc.Courses.Command.Publish(ctx, c.ID()); err != nil {
				t.Fatal(err)
			}
		}
		if archive {
			if _, err := svc.Courses.Command.Archive(ctx, c.ID()); err != nil {
				t.Fatal(err)
			}
		}
		return c
	}
	platform := coursesdomain.Offer{Audience: coursesdomain.AudiencePlatform, PriceRub: 4900}
	live := mk(platform, true, false)
	draft := mk(platform, false, false)
	archived := mk(platform, true, true)
	uni := mk(coursesdomain.Offer{}, true, false)

	// Программа живого курса: раздел из двух уроков, урок без раздела, скрытый урок.
	module, err := svc.Lessons.Command.CreateModule(ctx, live.ID(), "Основы")
	if err != nil {
		t.Fatal(err)
	}
	mid := module.ID()
	add := func(slug string, state lessonsdomain.State, moduleID *int64) int64 {
		l, err := svc.Lessons.Command.Create(ctx, live.ID(), lessonsdomain.Draft{Slug: slug, Title: "Урок " + slug, State: state, ModuleID: moduleID})
		if err != nil {
			t.Fatal(err)
		}
		return l.ID()
	}
	add("a", "", &mid)
	b := add("b", "", &mid)
	add("c", "", nil)
	add("hidden", lessonsdomain.StateDraft, nil)
	s.exec(`INSERT INTO core.tasks (type, slug, title, description, difficulty, language_id, kyu_tier, verified_at, course_id, lesson_id)
		VALUES ('code_judge', $1, 'Задача', 'условие', 'easy', 71, 10, now(), $2, $3)`, dbtest.Unique("pt"), live.ID(), b)

	// Отзыв с полным именем автора.
	student := s.user(nil)
	s.exec(`UPDATE core.users SET first_name = 'Алиса', last_name = 'Иванова' WHERE id = $1`, student)
	if _, err := svc.Enrollment.Command.Enroll(ctx, student, live.ID()); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Enrollment.Command.RecomputeProgress(ctx, student, live.ID(), 1, 2); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Reviews.Command.Rate(ctx, student, live.ID(), 5, "Отлично"); err != nil {
		t.Fatal(err)
	}

	r := chi.NewRouter() // без authSvc.Middleware: гость
	registerPublicCatalogRoutes(r, svc, hiddentasks.Finder{Lessons: svc.Lessons.Query, Tasks: svc.Tasks.Query}, func(next http.Handler) http.Handler { return next })
	get := func(path string) (int, []byte) {
		t.Helper()
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		return rec.Code, rec.Body.Bytes()
	}

	code, body := get("/public/courses")
	var list []publicCourseDTO
	if code != http.StatusOK || json.Unmarshal(body, &list) != nil {
		t.Fatalf("список: код %d, %s", code, body)
	}
	seen := map[string]publicCourseDTO{}
	for _, c := range list {
		seen[c.Slug] = c
	}
	got, ok := seen[live.Slug().String()]
	if !ok {
		t.Fatal("живой платформенный курс должен быть в витрине")
	}
	for _, c := range []*coursesdomain.Course{draft, archived, uni} {
		if _, bad := seen[c.Slug().String()]; bad {
			t.Fatalf("курс %s (%s/%s) не должен быть в публичной витрине", c.Slug(), c.Audience(), c.State())
		}
	}
	if got.PriceRub != 4900 || got.LessonsCount != 3 || got.TasksCount != 1 || got.StudentsCount != 1 || got.RatingCount != 1 || got.RatingAverage != 5 {
		t.Fatalf("карточка: %+v", got)
	}

	code, body = get("/public/courses/" + live.Slug().String())
	var detail publicCourseDetailDTO
	if code != http.StatusOK || json.Unmarshal(body, &detail) != nil {
		t.Fatalf("курс: код %d, %s", code, body)
	}
	if detail.CourseID != live.ID() || len(detail.Sections) != 2 || detail.Sections[0].Title != "Основы" || len(detail.Sections[0].Lessons) != 2 ||
		detail.Sections[1].Title != "" || len(detail.Sections[1].Lessons) != 1 {
		t.Fatalf("программа: %+v", detail.Sections)
	}
	if detail.Sections[0].Lessons[1].TasksCount != 1 {
		t.Fatalf("задач в уроке: %+v", detail.Sections[0].Lessons)
	}
	if len(detail.Reviews) != 1 || detail.Reviews[0].Author != "Алиса И." || detail.Reviews[0].Body != "Отлично" {
		t.Fatalf("отзывы для гостя: %+v", detail.Reviews)
	}

	for _, c := range []*coursesdomain.Course{draft, archived, uni} {
		if code, _ := get("/public/courses/" + c.Slug().String()); code != http.StatusNotFound {
			t.Fatalf("курс %s по ссылке: код %d, ожидали 404", c.Slug(), code)
		}
	}
	if code, _ := get("/public/courses/net-takogo"); code != http.StatusNotFound {
		t.Fatalf("несуществующий: код %d", code)
	}
}

func TestPublicAuthor(t *testing.T) {
	for in, want := range map[[2]string]string{
		{"Алиса Иванова", "alice"}:      "Алиса И.",
		{"Иван Петров Сидоров", "ivan"}: "Иван С.",
		{"Мадонна", "m"}:                "Мадонна",
		{"", "swift_fox"}:               "swift_fox",
	} {
		if got := publicAuthor(in[0], in[1]); got != want {
			t.Errorf("publicAuthor(%q, %q) = %q, ожидали %q", in[0], in[1], got, want)
		}
	}
}
