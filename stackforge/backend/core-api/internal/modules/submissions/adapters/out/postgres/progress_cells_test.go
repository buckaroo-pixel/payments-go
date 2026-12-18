package postgres

import (
	"context"
	"testing"
	"time"

	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db/dbtest"
)

// Ячейки журнала: пробные не в счёте, попытки до первого зачёта включительно,
// сдача после зачёта его не отменяет, ожидание проверки видно, чужие
// пользователи и задачи — нет.
func TestProgressCells(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	r := NewRepository(pool)
	member, other, outsider := dbtest.User(t, pool), dbtest.User(t, pool), dbtest.User(t, pool)
	task, foreignTask := dbtest.Task(t, pool), dbtest.Task(t, pool)

	base := time.Now().Add(-time.Hour).Truncate(time.Second)
	at := 0
	insert := func(task, user int64, status string, dry bool) {
		at++
		if _, err := pool.Exec(ctx, `INSERT INTO core.submissions (task_id, user_id, status, dry_run, created_at) VALUES ($1,$2,$3,$4,$5)`,
			task, user, status, dry, base.Add(time.Duration(at)*time.Minute)); err != nil {
			t.Fatal(err)
		}
	}
	insert(task, member, "failed", false)
	insert(task, member, "passed", true) // пробный зачёт — не зачёт
	insert(task, member, "failed", false)
	insert(task, member, "passed", false) // первый зачёт — третья настоящая сдача
	insert(task, member, "failed", false) // после зачёта
	insert(task, other, "failed", false)
	insert(task, other, "manual_review", false)
	insert(task, outsider, "passed", false)
	insert(foreignTask, member, "passed", false)

	cells, err := r.ProgressCells(ctx, []int64{member, other}, []int64{task})
	if err != nil {
		t.Fatal(err)
	}
	if len(cells) != 2 {
		t.Fatalf("ячеек %d, want 2: %+v", len(cells), cells)
	}
	for _, c := range cells {
		switch c.UserID {
		case member:
			if c.Attempts != 4 || c.AttemptsToPass != 3 || c.FirstPassedAt == nil || c.InReview {
				t.Errorf("member: %+v — want 4 сдачи, зачёт с 3-й", c)
			}
			if want := base.Add(4 * time.Minute); !c.FirstPassedAt.Equal(want) || !c.FirstAttemptAt.Equal(base.Add(time.Minute)) {
				t.Errorf("member: первая сдача %v, зачёт %v", c.FirstAttemptAt, c.FirstPassedAt)
			}
		case other:
			if c.Attempts != 2 || c.AttemptsToPass != 0 || c.FirstPassedAt != nil || !c.InReview {
				t.Errorf("other: %+v — want 2 сдачи, без зачёта, на проверке", c)
			}
		default:
			t.Errorf("чужая ячейка: %+v", c)
		}
	}

	empty, err := r.ProgressCells(ctx, nil, []int64{task})
	if err != nil || empty == nil || len(empty) != 0 {
		t.Fatalf("без участников: %v, %v — want пустой срез, не nil", empty, err)
	}
}
