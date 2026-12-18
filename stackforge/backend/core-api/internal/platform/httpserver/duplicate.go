package httpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	courseshttp "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/courses/adapters/in/http"
	lessonshttp "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/lessons/adapters/in/http"
	lessonsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/lessons/domain"
	tasksdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/tasks/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/composition"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/httpx"
)

// Копирование курса и урока — составное: читает и пишет courses, lessons и
// tasks через их публичные команды и запросы, ни один из модулей не знает
// про остальные. Копия не атомарна одной транзакцией (у каждого модуля своя),
// поэтому устроена так, чтобы незавершённая копия никому не была видна и
// убиралась сама: курс-копия всегда рождается черновиком (его не видят ни
// студенты, ни преподаватели), копия урока собирается с нуля, а при сбое всё
// созданное в этом вызове удаляется (курс — каскадом, урок — вместе с
// созданными задачами).
//
// Копируется содержимое: курс (название, описание, хайлайты), уроки с
// теорией и порядком, задачи со всеми полями, ярусами, тегами и тест-кейсами.
// Не копируется всё, что принадлежит людям: записи, потоки, приглашения,
// сдачи, обсуждения, оценки. Проверка задач (verified_at) тоже не
// копируется — она держится на контрольных прогонах, а у копии их нет:
// автору остаётся прогнать их заново (число таких задач — в ответе).

// duplicateCourseRequest — необязательные название и slug копии; без них
// берутся «<название> (копия)» и свободный «<slug>-copy[-N]».
type duplicateCourseRequest struct {
	Title string `json:"title"`
	Slug  string `json:"slug"`
}

type duplicateCourseResponse struct {
	Course          courseshttp.DTO `json:"course"`
	LessonsCount    int             `json:"lessons_count"`
	TasksCount      int             `json:"tasks_count"`
	UnverifiedTasks int             `json:"unverified_tasks"`
}

type duplicateLessonResponse struct {
	Lesson          lessonshttp.DTO `json:"lesson"`
	TasksCount      int             `json:"tasks_count"`
	UnverifiedTasks int             `json:"unverified_tasks"`
}

// registerDuplicateRoutes монтирует POST /courses/{id}/duplicate и
// POST /lessons/{id}/duplicate; права — те же, что у создания контента.
func registerDuplicateRoutes(r chi.Router, svc *composition.Services, canManage func(http.Handler) http.Handler) {
	r.With(canManage).Post("/courses/{id}/duplicate", handleDuplicateCourse(svc))
	r.With(canManage).Post("/lessons/{id}/duplicate", handleDuplicateLesson(svc))
}

func handleDuplicateCourse(svc *composition.Services) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := httpx.ParseIDParam(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		var req duplicateCourseRequest
		if r.ContentLength != 0 {
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				httpx.WriteError(w, apperr.Invalid("невалидный JSON"))
				return
			}
		}
		resp, err := duplicateCourse(r.Context(), svc, id, req)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusCreated, resp)
	}
}

func handleDuplicateLesson(svc *composition.Services) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := httpx.ParseIDParam(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		resp, err := duplicateLesson(r.Context(), svc, id)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusCreated, resp)
	}
}

// duplicateCourse копирует курс целиком в новый черновик: курс сначала
// превращается в документ экспорта, затем собирается из него заново — копия и
// импорт на другом стенде идут одним путём (course_transfer.go).
func duplicateCourse(ctx context.Context, svc *composition.Services, courseID int64, req duplicateCourseRequest) (*duplicateCourseResponse, error) {
	doc, err := buildCourseDoc(ctx, svc, courseID)
	if err != nil {
		return nil, err
	}
	title := strings.TrimSpace(req.Title)
	if title == "" {
		title = doc.Course.Title + " (копия)"
	}
	slug := strings.TrimSpace(req.Slug)
	if slug == "" {
		all, err := svc.Courses.Query.List(ctx)
		if err != nil {
			return nil, err
		}
		taken := make(map[string]bool, len(all))
		for _, c := range all {
			taken[c.Slug().String()] = true
		}
		slug = freeSlug(doc.Course.Slug, taken)
	}
	return importCourseDoc(ctx, svc, doc, slug, title)
}

// duplicateLesson копирует урок с его практикой в тот же курс, сразу после
// оригинала.
func duplicateLesson(ctx context.Context, svc *composition.Services, lessonID int64) (resp *duplicateLessonResponse, err error) {
	src, err := svc.Lessons.Query.Get(ctx, lessonID)
	if err != nil {
		return nil, err
	}
	courseID := src.CourseID()

	siblings, err := svc.Lessons.Query.ListByCourse(ctx, courseID)
	if err != nil {
		return nil, err
	}
	takenLessons := make(map[string]bool, len(siblings))
	for _, l := range siblings {
		takenLessons[l.Slug().String()] = true
	}
	courseTasks, err := svc.Tasks.Query.ListByCourse(ctx, courseID)
	if err != nil {
		return nil, err
	}
	takenTasks := make(map[string]bool, len(courseTasks))
	for _, t := range courseTasks {
		takenTasks[t.Slug().String()] = true
	}

	dst, err := svc.Lessons.Command.Create(ctx, courseID, lessonsdomain.Draft{
		Slug: freeSlug(src.Slug().String(), takenLessons), Title: src.Title() + " (копия)",
		Theory: src.Theory(), Position: src.Position(),
		// Копия урока — черновик: в идущем курсе её сначала доводят, потом открывают.
		State: lessonsdomain.StateDraft,
		// Копия стоит сразу за оригиналом, поэтому остаётся в его разделе.
		ModuleID: src.ModuleID(),
	})
	if err != nil {
		return nil, err
	}
	var created []int64
	defer func() {
		if err != nil {
			bg := context.WithoutCancel(ctx)
			for _, id := range created {
				_ = svc.Tasks.Command.Delete(bg, id)
			}
			_ = svc.Lessons.Command.Delete(bg, dst.ID())
		}
	}()

	tasks, err := svc.Tasks.Query.ListByLesson(ctx, lessonID)
	if err != nil {
		return nil, err
	}
	taskIDs := make([]int64, len(tasks))
	for i, t := range tasks {
		taskIDs[i] = t.ID()
	}
	tags, err := svc.Tasks.Query.TagsBatch(ctx, taskIDs)
	if err != nil {
		return nil, err
	}
	unverified := 0
	for _, t := range tasks {
		slug := freeSlug(t.Slug().String(), takenTasks)
		takenTasks[slug] = true
		did := dst.ID()
		nt, err := copyTask(ctx, svc, t, courseID, &did, slug, tags[t.ID()])
		if nt != nil {
			created = append(created, nt.ID())
		}
		if err != nil {
			return nil, fmt.Errorf("копия задачи %q: %w", t.Title(), err)
		}
		if nt.RequiresVerification() {
			unverified++
		}
	}

	// Копия встаёт сразу за оригиналом: позиции у уроков могли быть любыми
	// (у новых уроков — 0), поэтому порядок задаётся явно, целиком.
	order := make([]int64, 0, len(siblings)+1)
	for _, l := range siblings {
		order = append(order, l.ID())
		if l.ID() == lessonID {
			order = append(order, dst.ID())
		}
	}
	if err := svc.Lessons.Command.Reorder(ctx, courseID, order); err != nil {
		return nil, err
	}
	dst, err = svc.Lessons.Query.Get(ctx, dst.ID())
	if err != nil {
		return nil, err
	}
	return &duplicateLessonResponse{Lesson: lessonshttp.NewDTO(dst), TasksCount: len(tasks), UnverifiedTasks: unverified}, nil
}

// copyTask создаёт копию задачи в курсе courseID: те же поля, ярус, теги и
// тест-кейсы. При ошибке на середине возвращает уже созданную задачу вместе
// с ошибкой — вызывающий решает, что убирать.
func copyTask(ctx context.Context, svc *composition.Services, src *tasksdomain.Task, courseID int64, lessonID *int64, slug string, tags []string) (*tasksdomain.Task, error) {
	nt, err := svc.Tasks.Command.Create(ctx, courseID, tasksdomain.Draft{
		Slug: slug, Title: src.Title(), Description: src.Description(), Difficulty: src.Difficulty(),
		LessonID: lessonID, LanguageID: src.LanguageID(), CPUTimeLimit: src.CPUTimeLimit(),
		CheckMode: src.CheckMode(), CheckerScript: src.CheckerScript(), DiagnosticScript: src.DiagnosticScript(),
		SandboxTTLMinutes: src.SandboxTTLMinutes(),
	})
	if err != nil {
		return nil, err
	}
	if !sameTier(nt, src) {
		if nt, err = svc.Tasks.Command.SetTier(ctx, nt.ID(), src.KyuTier(), src.DanTier()); err != nil {
			return nt, err
		}
	}
	if len(tags) > 0 {
		if err := svc.Tasks.Command.SetTags(ctx, nt.ID(), tags); err != nil {
			return nt, err
		}
	}
	cases, err := svc.Tasks.Query.ListTestCases(ctx, src.ID())
	if err != nil {
		return nt, err
	}
	for _, c := range cases {
		if _, err := svc.Tasks.Command.AddTestCase(ctx, nt.ID(), c.Name(), c.Input(), c.ExpectedOutput(), c.Hidden()); err != nil {
			return nt, err
		}
	}
	// Тест-кейсы снимают проверку; перечитываем задачу, чтобы вызывающий видел
	// её настоящее состояние.
	if got, err := svc.Tasks.Query.Get(ctx, nt.ID()); err == nil {
		nt = got
	}
	return nt, nil
}

func sameTier(a, b *tasksdomain.Task) bool {
	return intPtrEq(a.KyuTier(), b.KyuTier()) && intPtrEq(a.DanTier(), b.DanTier())
}

func intPtrEq(a, b *int) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

// freeSlug — «<base>-copy», затем «<base>-copy-2», «-3», … первый, которого
// нет в taken.
func freeSlug(base string, taken map[string]bool) string {
	candidate := base + "-copy"
	for n := 2; taken[candidate]; n++ {
		candidate = fmt.Sprintf("%s-copy-%d", base, n)
	}
	return candidate
}
