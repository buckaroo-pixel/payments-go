package postgres_test

import (
	"context"
	"testing"

	taskspostgres "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/tasks/adapters/out/postgres"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db/dbtest"
)

// Задачи по урокам для набора курсов: только задачи с уроком, каждая в
// своём курсе и уроке; задача курса без урока не попадает.
func TestListLessonTaskIDsByCourses(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	repo := taskspostgres.NewRepository(pool)
	a, b := dbtest.Course(t, pool), dbtest.Course(t, pool)

	lesson := func(course int64) int64 {
		t.Helper()
		var id int64
		if err := pool.QueryRow(ctx, `INSERT INTO core.lessons (course_id, slug, title, theory, position) VALUES ($1, $2, 'у', '', 1) RETURNING id`,
			course, dbtest.Unique("l")).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	task := func(course int64, lessonID *int64) int64 {
		t.Helper()
		var id int64
		if err := pool.QueryRow(ctx, `INSERT INTO core.tasks (slug, title, difficulty, type, course_id, lesson_id) VALUES ($1, 'з', 'easy', 'code_judge', $2, $3) RETURNING id`,
			dbtest.Unique("t"), course, lessonID).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	la, lb := lesson(a), lesson(b)
	ta1, ta2, tb := task(a, &la), task(a, &la), task(b, &lb)
	task(a, nil)

	got, err := repo.ListLessonTaskIDsByCourses(ctx, []int64{a, b})
	if err != nil {
		t.Fatal(err)
	}
	if ids := got[a][la]; len(ids) != 2 || ids[0] != ta1 || ids[1] != ta2 || len(got[a]) != 1 {
		t.Fatalf("курс a: %+v", got[a])
	}
	if ids := got[b][lb]; len(ids) != 1 || ids[0] != tb {
		t.Fatalf("курс b: %+v", got[b])
	}
}
