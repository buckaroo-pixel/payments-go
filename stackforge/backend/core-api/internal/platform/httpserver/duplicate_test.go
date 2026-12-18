package httpserver

import (
	"context"
	"errors"
	"testing"

	coursesdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/courses/domain"
	lessonsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/lessons/domain"
	tasksdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/tasks/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/composition"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db/dbtest"
)

// dupFixture — курс с двумя уроками: в первом две задачи (теги, тест-кейсы,
// свой ярус), второй — только теория; плюс задача курса вне уроков.
type dupFixture struct {
	course        int64
	lesson1       int64
	lesson2       int64
	taskWithCases int64
}

func seedDupCourse(t *testing.T, svc *composition.Services, cleanup func(string, int64)) dupFixture {
	t.Helper()
	ctx := context.Background()
	c, err := svc.Courses.Command.Create(ctx, dbtest.Unique("dup"), "Исходный курс", "описание", []string{"раз", "два"}, "code_judge", coursesdomain.Offer{})
	if err != nil {
		t.Fatal(err)
	}
	cleanup("courses", c.ID())
	l1, err := svc.Lessons.Command.Create(ctx, c.ID(), lessonsdomain.Draft{Slug: "l1", Title: "Первый", Theory: "теория 1", Position: 1})
	if err != nil {
		t.Fatal(err)
	}
	l2, err := svc.Lessons.Command.Create(ctx, c.ID(), lessonsdomain.Draft{Slug: "l2", Title: "Второй", Theory: "теория 2", Position: 2})
	if err != nil {
		t.Fatal(err)
	}
	lang, cpu := 71, 2.5
	mk := func(slug string, lesson *int64) *tasksdomain.Task {
		task, err := svc.Tasks.Command.Create(ctx, c.ID(), tasksdomain.Draft{
			Slug: slug, Title: "Задача " + slug, Description: "условие", Difficulty: tasksdomain.Difficulty("easy"),
			LessonID: lesson, LanguageID: &lang, CPUTimeLimit: &cpu,
		})
		if err != nil {
			t.Fatal(err)
		}
		return task
	}
	l1id := l1.ID()
	a, b, loose := mk("a", &l1id), mk("b", &l1id), mk("loose", nil)
	_ = loose
	for _, tc := range []struct {
		name, in, out string
		hidden        bool
	}{{"открытый", "1", "1", false}, {"скрытый", "2", "2", true}} {
		if _, err := svc.Tasks.Command.AddTestCase(ctx, a.ID(), tc.name, tc.in, tc.out, tc.hidden); err != nil {
			t.Fatal(err)
		}
	}
	if err := svc.Tasks.Command.SetTags(ctx, a.ID(), []string{"циклы", "строки"}); err != nil {
		t.Fatal(err)
	}
	k := 3
	if _, err := svc.Tasks.Command.SetTier(ctx, b.ID(), &k, nil); err != nil {
		t.Fatal(err)
	}
	return dupFixture{course: c.ID(), lesson1: l1.ID(), lesson2: l2.ID(), taskWithCases: a.ID()}
}

// Копия курса — черновик с теми же уроками (теория, порядок), задачами
// (привязка к урокам, ярус, теги, тест-кейсы); исходный курс не меняется,
// проверка задач не копируется.
func TestDuplicateCourse(t *testing.T) {
	svc, pool := opsServices(t)
	seed := opsSeed{t: t, pool: pool, ctx: context.Background()}
	ctx := context.Background()
	fx := seedDupCourse(t, svc, func(table string, id int64) { seed.cleanup(table, id) })

	resp, err := duplicateCourse(ctx, svc, fx.course, duplicateCourseRequest{})
	if err != nil {
		t.Fatal(err)
	}
	seed.cleanup("courses", resp.Course.ID)

	if resp.Course.State != "draft" || resp.Course.Title != "Исходный курс (копия)" || len(resp.Course.Highlights) != 2 {
		t.Fatalf("курс-копия: %+v", resp.Course)
	}
	if resp.LessonsCount != 2 || resp.TasksCount != 3 || resp.UnverifiedTasks != 3 {
		t.Fatalf("счётчики: %+v", resp)
	}

	lessons, err := svc.Lessons.Query.ListByCourse(ctx, resp.Course.ID)
	if err != nil || len(lessons) != 2 || lessons[0].Title() != "Первый" || lessons[0].Theory() != "теория 1" || lessons[1].Title() != "Второй" {
		t.Fatalf("уроки копии: %v, %v", lessons, err)
	}
	tasks, err := svc.Tasks.Query.ListByCourse(ctx, resp.Course.ID)
	if err != nil || len(tasks) != 3 {
		t.Fatalf("задачи копии: %v, %v", tasks, err)
	}
	var a, b, loose *tasksdomain.Task
	for _, task := range tasks {
		switch task.Slug().String() {
		case "a":
			a = task
		case "b":
			b = task
		case "loose":
			loose = task
		}
	}
	if a == nil || b == nil || loose == nil {
		t.Fatalf("не все задачи скопированы: %v", tasks)
	}
	if a.LessonID() == nil || *a.LessonID() != lessons[0].ID() || b.LessonID() == nil || *b.LessonID() != lessons[0].ID() || loose.LessonID() != nil {
		t.Fatal("привязка задач к урокам копии нарушена")
	}
	if b.KyuTier() == nil || *b.KyuTier() != 3 || b.DanTier() != nil {
		t.Fatalf("ярус не скопирован: %v/%v", b.KyuTier(), b.DanTier())
	}
	if a.Verified() {
		t.Fatal("проверка задачи не должна копироваться")
	}
	cases, err := svc.Tasks.Query.ListTestCases(ctx, a.ID())
	if err != nil || len(cases) != 2 || cases[0].Name() != "открытый" || cases[1].Hidden() != true {
		t.Fatalf("тест-кейсы: %v, %v", cases, err)
	}
	tags, _ := svc.Tasks.Query.Tags(ctx, a.ID())
	if len(tags) != 2 {
		t.Fatalf("теги: %v", tags)
	}

	// Исходный курс не тронут.
	srcTasks, _ := svc.Tasks.Query.ListByCourse(ctx, fx.course)
	if len(srcTasks) != 3 {
		t.Fatalf("в исходном курсе %d задач", len(srcTasks))
	}

	// Второй вызов получает следующий свободный slug; занятый явный — 409.
	again, err := duplicateCourse(ctx, svc, fx.course, duplicateCourseRequest{})
	if err != nil {
		t.Fatal(err)
	}
	seed.cleanup("courses", again.Course.ID)
	if again.Course.Slug == resp.Course.Slug {
		t.Fatal("у двух копий одинаковый slug")
	}
	_, err = duplicateCourse(ctx, svc, fx.course, duplicateCourseRequest{Slug: resp.Course.Slug})
	var ae *apperr.Error
	if !errors.As(err, &ae) {
		t.Fatalf("занятый slug: %v, ожидали apperr", err)
	}
}

// Копия урока встаёт сразу за оригиналом, берёт его задачи с уникальными slug
// и тест-кейсами; оригинал и его задачи остаются на месте.
func TestDuplicateLesson(t *testing.T) {
	svc, pool := opsServices(t)
	seed := opsSeed{t: t, pool: pool, ctx: context.Background()}
	ctx := context.Background()
	fx := seedDupCourse(t, svc, func(table string, id int64) { seed.cleanup(table, id) })

	resp, err := duplicateLesson(ctx, svc, fx.lesson1)
	if err != nil {
		t.Fatal(err)
	}
	if resp.TasksCount != 2 || resp.Lesson.Title != "Первый (копия)" || resp.Lesson.Theory != "теория 1" {
		t.Fatalf("копия урока: %+v", resp)
	}

	lessons, err := svc.Lessons.Query.ListByCourse(ctx, fx.course)
	if err != nil || len(lessons) != 3 {
		t.Fatalf("уроки курса: %v, %v", lessons, err)
	}
	if lessons[0].ID() != fx.lesson1 || lessons[1].ID() != resp.Lesson.ID || lessons[2].ID() != fx.lesson2 {
		t.Fatalf("копия должна стоять сразу за оригиналом: %d %d %d", lessons[0].ID(), lessons[1].ID(), lessons[2].ID())
	}

	copied, err := svc.Tasks.Query.ListByLesson(ctx, resp.Lesson.ID)
	if err != nil || len(copied) != 2 {
		t.Fatalf("задачи копии урока: %v, %v", copied, err)
	}
	for _, task := range copied {
		if task.Slug().String() != "a-copy" && task.Slug().String() != "b-copy" {
			t.Fatalf("slug копии задачи: %s", task.Slug())
		}
		if task.Slug().String() == "a-copy" {
			if cases, _ := svc.Tasks.Query.ListTestCases(ctx, task.ID()); len(cases) != 2 {
				t.Fatalf("у копии a тест-кейсов %d", len(cases))
			}
		}
	}
	if orig, _ := svc.Tasks.Query.ListByLesson(ctx, fx.lesson1); len(orig) != 2 {
		t.Fatalf("у оригинала %d задач", len(orig))
	}
}

// Сбой посреди копирования курса не оставляет недоделанный черновик: курс-копия
// удаляется вместе со всем, что успели создать.
func TestDuplicateCourseCleansUpOnFailure(t *testing.T) {
	svc, pool := opsServices(t)
	seed := opsSeed{t: t, pool: pool, ctx: context.Background()}
	ctx := context.Background()
	fx := seedDupCourse(t, svc, func(table string, id int64) { seed.cleanup(table, id) })
	// Задача с пустым названием в базу попадает напрямую, а доменный
	// конструктор её не принимает — копирование упадёт на ней.
	seed.exec(`INSERT INTO core.tasks (course_id, slug, title, difficulty, type, language_id) VALUES ($1, 'broken', '', 'easy', 'code_judge', 71)`, fx.course)

	if _, err := duplicateCourse(ctx, svc, fx.course, duplicateCourseRequest{Slug: "dup-fail-copy"}); err == nil {
		t.Fatal("копирование с битой задачей должно падать")
	}
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM core.courses WHERE slug = 'dup-fail-copy'`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("курс-копия остался после сбоя: %d, %v", n, err)
	}
}
