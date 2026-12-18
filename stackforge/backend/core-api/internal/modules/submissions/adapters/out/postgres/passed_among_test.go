package postgres

import (
	"context"
	"sort"
	"testing"

	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db/dbtest"
)

// Пройденные среди набора: зачтённые не пробные, без повторов, чужие
// пользователи, провалы, пробные запуски и задачи вне набора не считаются.
func TestListPassedAmong(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	r := NewRepository(pool)
	me, other := dbtest.User(t, pool), dbtest.User(t, pool)
	solved, failed, dry, outside, byOther := dbtest.Task(t, pool), dbtest.Task(t, pool), dbtest.Task(t, pool), dbtest.Task(t, pool), dbtest.Task(t, pool)

	add := func(user, task int64, status string, dryRun bool) {
		t.Helper()
		if _, err := pool.Exec(ctx, `INSERT INTO core.submissions (task_id, user_id, status, dry_run) VALUES ($1, $2, $3, $4)`, task, user, status, dryRun); err != nil {
			t.Fatal(err)
		}
	}
	add(me, solved, "passed", false)
	add(me, solved, "passed", false) // повтор
	add(me, failed, "failed", false)
	add(me, dry, "passed", true)
	add(me, outside, "passed", false)
	add(other, byOther, "passed", false)

	got, err := r.ListPassedAmong(ctx, me, []int64{solved, failed, dry, byOther})
	if err != nil {
		t.Fatal(err)
	}
	sort.Slice(got, func(i, j int) bool { return got[i] < got[j] })
	if len(got) != 1 || got[0] != solved {
		t.Fatalf("пройденные среди набора: %v, ожидали [%d]", got, solved)
	}
	if empty, err := r.ListPassedAmong(ctx, me, nil); err != nil || len(empty) != 0 {
		t.Fatalf("пустой набор: %v, %v", empty, err)
	}
}
