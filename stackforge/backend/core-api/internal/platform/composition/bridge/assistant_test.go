package bridge_test

import (
	"context"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/hiddentasks"
	"testing"

	"github.com/redis/go-redis/v9"

	assistantport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/assistant/application/port"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/composition"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/composition/bridge"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/config"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db/dbtest"
)

// Инструменты Stacky читают задачи через мост с теми же правилами видимости,
// что и интерфейс: студент не видит непроверенную миссию и задачу черновика
// курса, преподаватель видит; фильтры (сложность, тир, тег, «нерешённые»)
// работают на настоящем Postgres.
func TestAssistantTasksBridge(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	rdb := redis.NewClient(&redis.Options{Addr: "127.0.0.1:1"}) // лениво, никуда не ходит
	t.Cleanup(func() { _ = rdb.Close() })
	svc := composition.Build(&config.Config{}, pool, rdb)
	cat := bridge.NewAssistantTasks(svc.Tasks.Query, svc.Courses.Query, svc.Enrollment.Query, svc.Submissions.Query, svc.Rank.Query, svc.Duels.Query, svc.Users.Query, hiddentasks.Finder{Lessons: svc.Lessons.Query, Tasks: svc.Tasks.Query})

	prefix := dbtest.Unique("asst")
	student, teacher := dbtest.User(t, pool), dbtest.User(t, pool)
	if _, err := pool.Exec(ctx, `UPDATE core.users SET role = 'teacher' WHERE id = $1`, teacher); err != nil {
		t.Fatal(err)
	}

	tagID := int64(0)
	if err := pool.QueryRow(ctx, `INSERT INTO core.tags (name) VALUES ($1) RETURNING id`, prefix).Scan(&tagID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM core.tags WHERE id = $1`, tagID) })

	mission := func(title, difficulty string, kyu int, verified bool) int64 {
		var id int64
		verifiedAt := "NULL"
		if verified {
			verifiedAt = "now()"
		}
		if err := pool.QueryRow(ctx, `INSERT INTO core.tasks (type, slug, title, description, difficulty, language_id, kyu_tier, verified_at)
			VALUES ('code_judge', $1, $2, $3, $4, 71, $5, `+verifiedAt+`) RETURNING id`,
			dbtest.Unique("asst-task"), prefix+" "+title, "Условие: "+title, difficulty, kyu).Scan(&id); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM core.tasks WHERE id = $1`, id) })
		if _, err := pool.Exec(ctx, `INSERT INTO core.task_tags (task_id, tag_id) VALUES ($1, $2)`, id, tagID); err != nil {
			t.Fatal(err)
		}
		return id
	}
	easy := mission("простая", "easy", 9, true)
	hard := mission("сложная", "hard", 5, true)
	hidden := mission("непроверенная", "easy", 9, false)

	// Задача черновика курса.
	var draftCourse int64
	if err := pool.QueryRow(ctx, `INSERT INTO core.courses (slug, title, type, state) VALUES ($1, 'черновик', 'code_judge', 'draft') RETURNING id`, dbtest.Unique("asst-course")).Scan(&draftCourse); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM core.courses WHERE id = $1`, draftCourse) })
	var courseTask int64
	if err := pool.QueryRow(ctx, `INSERT INTO core.tasks (course_id, type, slug, title, description, difficulty, language_id, verified_at)
		VALUES ($1, 'code_judge', $2, 'в черновике', 'описание', 'easy', 71, now()) RETURNING id`, draftCourse, dbtest.Unique("asst-task")).Scan(&courseTask); err != nil {
		t.Fatal(err)
	}

	ids := func(items []assistantport.TaskBrief) map[int64]bool {
		m := map[int64]bool{}
		for _, it := range items {
			m[it.ID] = true
		}
		return m
	}
	search := func(actor int64, q assistantport.TaskQuery) ([]assistantport.TaskBrief, int) {
		t.Helper()
		q.Tags = []string{prefix} // изолируем от остальных данных базы
		if q.Limit == 0 {
			q.Limit = 8
		}
		items, total, err := cat.SearchTasks(ctx, assistantport.Actor{UserID: actor}, q)
		if err != nil {
			t.Fatal(err)
		}
		return items, total
	}

	// Видимость: студент — только проверенные, преподаватель — все.
	items, total := search(student, assistantport.TaskQuery{})
	if got := ids(items); total != 2 || !got[easy] || !got[hard] || got[hidden] {
		t.Fatalf("студент: total=%d ids=%v", total, got)
	}
	if items, total = search(teacher, assistantport.TaskQuery{}); total != 3 || !ids(items)[hidden] {
		t.Fatalf("преподаватель: total=%d", total)
	}

	// Фильтры.
	if items, _ = search(student, assistantport.TaskQuery{Difficulties: []string{"hard"}}); len(items) != 1 || items[0].ID != hard || items[0].Tier != "5 кю" || items[0].Points == 0 {
		t.Fatalf("сложность hard: %+v", items)
	}
	if items, _ = search(student, assistantport.TaskQuery{Tier: "k9"}); len(items) != 1 || items[0].ID != easy {
		t.Fatalf("тир k9: %+v", items)
	}
	if items, _ = search(student, assistantport.TaskQuery{Text: "сложная"}); len(items) != 1 || items[0].ID != hard {
		t.Fatalf("текст: %+v", items)
	}
	if items, _ = search(student, assistantport.TaskQuery{Sort: "hard"}); len(items) != 2 || items[0].ID != hard {
		t.Fatalf("порядок «сначала сложные»: %+v", items)
	}

	// Нерешённые: решённая студентом задача пропадает, состояние отражается.
	if _, err := pool.Exec(ctx, `INSERT INTO core.submissions (task_id, user_id, status, dry_run) VALUES ($1, $2, 'passed', false)`, easy, student); err != nil {
		t.Fatal(err)
	}
	if items, _ = search(student, assistantport.TaskQuery{OnlyUnsolved: true}); len(items) != 1 || items[0].ID != hard {
		t.Fatalf("нерешённые: %+v", items)
	}
	if items, _ = search(student, assistantport.TaskQuery{}); !func() bool {
		for _, it := range items {
			if it.ID == easy && it.State == "solved" {
				return true
			}
		}
		return false
	}() {
		t.Fatalf("состояние «решена» не проставлено: %+v", items)
	}

	// Чтение одной задачи.
	d, err := cat.GetTask(ctx, assistantport.Actor{UserID: student}, easy)
	if err != nil || d == nil || d.Description != "Условие: простая" || len(d.Tags) != 1 {
		t.Fatalf("GetTask: %+v err=%v", d, err)
	}
	if d, err = cat.GetTask(ctx, assistantport.Actor{UserID: student}, hidden); err != nil || d != nil {
		t.Fatalf("непроверенная студенту: %+v err=%v", d, err)
	}
	if d, err = cat.GetTask(ctx, assistantport.Actor{UserID: teacher}, hidden); err != nil || d == nil {
		t.Fatalf("непроверенная преподавателю: %+v err=%v", d, err)
	}
	if d, err = cat.GetTask(ctx, assistantport.Actor{UserID: student}, courseTask); err != nil || d != nil {
		t.Fatalf("задача черновика курса студенту: %+v err=%v", d, err)
	}
	if d, err = cat.GetTask(ctx, assistantport.Actor{UserID: student}, 999999999); err != nil || d != nil {
		t.Fatalf("несуществующая: %+v err=%v", d, err)
	}
}

// Курсы и прогресс для инструментов Stacky на настоящем Postgres: черновик
// скрыт от студента, прогресс и «продолжить с» считаются по решённому,
// сводка пользователя показывает записи на курсы.
func TestAssistantCoursesBridge(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	rdb := redis.NewClient(&redis.Options{Addr: "127.0.0.1:1"})
	t.Cleanup(func() { _ = rdb.Close() })
	svc := composition.Build(&config.Config{}, pool, rdb)
	cat := bridge.NewAssistantCourses(svc.Courses.Query, svc.Enrollment.Query, svc.Lessons.Query, svc.Tasks.Query, svc.Submissions.Query, svc.Rank.Query, svc.Duels.Query, svc.Users.Query, hiddentasks.Finder{Lessons: svc.Lessons.Query, Tasks: svc.Tasks.Query})

	prefix := dbtest.Unique("asc")
	student, admin := dbtest.User(t, pool), dbtest.User(t, pool)
	if _, err := pool.Exec(ctx, `UPDATE core.users SET role = 'admin' WHERE id = $1`, admin); err != nil {
		t.Fatal(err)
	}
	mkCourse := func(title, state string) int64 {
		var id int64
		if err := pool.QueryRow(ctx, `INSERT INTO core.courses (slug, title, description, type, state) VALUES ($1, $2, 'описание', 'code_judge', $3) RETURNING id`,
			dbtest.Unique("asc-course"), prefix+" "+title, state).Scan(&id); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM core.courses WHERE id = $1`, id) })
		return id
	}
	live, draft := mkCourse("живой", "live"), mkCourse("черновик", "draft")

	// Два урока по одной задаче; первый студент решил, записан на курс.
	var lessons [2]int64
	var tasks [2]int64
	for i := range lessons {
		if err := pool.QueryRow(ctx, `INSERT INTO core.lessons (course_id, slug, title, theory, position) VALUES ($1, $2, $3, '', $4) RETURNING id`,
			live, dbtest.Unique("asc-lesson"), []string{"Первый урок", "Второй урок"}[i], i+1).Scan(&lessons[i]); err != nil {
			t.Fatal(err)
		}
		if err := pool.QueryRow(ctx, `INSERT INTO core.tasks (course_id, lesson_id, type, slug, title, description, difficulty, language_id, verified_at)
			VALUES ($1, $2, 'code_judge', $3, 'задача', 'описание', 'easy', 71, now()) RETURNING id`, live, lessons[i], dbtest.Unique("asc-task")).Scan(&tasks[i]); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := pool.Exec(ctx, `INSERT INTO core.enrollments (user_id, course_id, progress) VALUES ($1, $2, 50)`, student, live); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO core.submissions (task_id, user_id, status, dry_run) VALUES ($1, $2, 'passed', false)`, tasks[0], student); err != nil {
		t.Fatal(err)
	}

	// Видимость: студент не видит черновик, админ видит.
	found, _, err := cat.SearchCourses(ctx, assistantport.Actor{UserID: student}, prefix, 10)
	if err != nil || len(found) != 1 || found[0].ID != live || !found[0].Enrolled || found[0].Progress != 50 || found[0].Lessons != 2 || found[0].Tasks != 2 {
		t.Fatalf("студент: %+v err=%v", found, err)
	}
	if found, _, _ = cat.SearchCourses(ctx, assistantport.Actor{UserID: admin}, prefix, 10); len(found) != 2 {
		t.Fatalf("админ видит %d курсов, ожидали 2 (с черновиком)", len(found))
	}
	if d, err := cat.GetCourse(ctx, assistantport.Actor{UserID: student}, draft); err != nil || d != nil {
		t.Fatalf("черновик студенту: %+v err=%v", d, err)
	}

	// Оглавление: решённое отражено, продолжать — со второго урока.
	d, err := cat.GetCourse(ctx, assistantport.Actor{UserID: student}, live)
	if err != nil || d == nil || len(d.Lessons) != 2 {
		t.Fatalf("курс: %+v err=%v", d, err)
	}
	if d.Lessons[0].Passed != 1 || d.Lessons[1].Passed != 0 || d.NextLesson == nil || d.NextLesson.ID != lessons[1] {
		t.Fatalf("оглавление: %+v next=%+v", d.Lessons, d.NextLesson)
	}

	// Сводка пользователя.
	p, err := cat.MyProgress(ctx, assistantport.Actor{UserID: student})
	if err != nil || p.Solved != 1 || p.Points == 0 || p.Kyu == 0 {
		t.Fatalf("прогресс: %+v err=%v", p, err)
	}
	var mine *assistantport.CourseProgress
	for i := range p.Courses {
		if p.Courses[i].CourseID == live {
			mine = &p.Courses[i]
		}
	}
	if mine == nil || mine.Progress != 50 || mine.NextLesson == nil || mine.NextLesson.ID != lessons[1] {
		t.Fatalf("курсы в сводке: %+v", p.Courses)
	}
}
