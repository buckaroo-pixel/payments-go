package postgres

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"
)

// Порядок каталога «по проценту сдач»: процент по убыванию (как у
// TaskStatsBatch — пробные запуски не в счёт, без решённых исходов — 0),
// задачи без сдач в конце, при равенстве — исходный порядок id, окно — в SQL.
func TestPageBySuccessRate(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	r := NewRepository(pool)
	stamp := time.Now().UnixNano()

	var user int64
	if err := pool.QueryRow(ctx, `INSERT INTO core.users (email, password_hash) VALUES ($1,'x') RETURNING id`, fmt.Sprintf("rate%d@rate.test", stamp)).Scan(&user); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM core.users WHERE id = $1`, user) })
	newTask := func(n int) int64 {
		var id int64
		if err := pool.QueryRow(ctx, `INSERT INTO core.tasks (type, slug, title, description, difficulty, language_id, kyu_tier)
			VALUES ('code_judge',$1,'t','d','easy',71,8) RETURNING id`, fmt.Sprintf("rate-%d-%d", stamp, n)).Scan(&id); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM core.tasks WHERE id = $1`, id) })
		return id
	}
	sub := func(task int64, status string, dry bool) {
		if _, err := pool.Exec(ctx, `INSERT INTO core.submissions (task_id, user_id, status, dry_run) VALUES ($1,$2,$3,$4)`, task, user, status, dry); err != nil {
			t.Fatal(err)
		}
	}

	none, half, full, pending, halfToo := newTask(1), newTask(2), newTask(3), newTask(4), newTask(5)
	sub(half, "passed", false)
	sub(half, "failed", false)
	sub(half, "passed", true) // пробный — не в счёт, иначе было бы 66%
	sub(full, "passed", false)
	sub(pending, "manual_review", false) // сдача есть, решённых исходов нет — 0%
	sub(halfToo, "failed", false)
	sub(halfToo, "passed", false)

	// Исходный порядок (как отдал бы tasks «по уровню»): halfToo раньше half.
	ids := []int64{none, halfToo, pending, half, full}
	want := []int64{full, halfToo, half, pending, none}

	all, err := r.PageBySuccessRate(ctx, ids, 0, 100)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(all, want) {
		t.Errorf("порядок: %v, ожидали %v", all, want)
	}
	var paged []int64
	for offset := 0; offset < len(ids); offset += 2 {
		page, err := r.PageBySuccessRate(ctx, ids, offset, 2)
		if err != nil {
			t.Fatal(err)
		}
		paged = append(paged, page...)
	}
	if !slices.Equal(paged, want) {
		t.Errorf("постранично: %v, ожидали %v", paged, want)
	}
	if empty, err := r.PageBySuccessRate(ctx, ids, 10, 2); err != nil || empty == nil || len(empty) != 0 {
		t.Errorf("за концом — пустой срез, не nil: %v, %v", empty, err)
	}
}
