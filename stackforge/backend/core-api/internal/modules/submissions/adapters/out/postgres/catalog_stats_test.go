package postgres

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"
)

// Порядок каталога «популярные» (число разных решивших, пробные и
// незачтённые не в счёт, при равенстве — исходный порядок) и наборы
// «решённые/начатые» зрителя для фильтра ?status=.
func TestPageBySolversAndViewerTaskSets(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	r := NewRepository(pool)
	stamp := time.Now().UnixNano()

	newUser := func(n int) int64 {
		var id int64
		if err := pool.QueryRow(ctx, `INSERT INTO core.users (email, password_hash) VALUES ($1,'x') RETURNING id`, fmt.Sprintf("pop%d-%d@pop.test", stamp, n)).Scan(&id); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM core.users WHERE id = $1`, id) })
		return id
	}
	newTask := func(n int) int64 {
		var id int64
		if err := pool.QueryRow(ctx, `INSERT INTO core.tasks (type, slug, title, description, difficulty, language_id, kyu_tier)
			VALUES ('code_judge',$1,'t','d','easy',71,8) RETURNING id`, fmt.Sprintf("pop-%d-%d", stamp, n)).Scan(&id); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM core.tasks WHERE id = $1`, id) })
		return id
	}
	sub := func(task, user int64, status string, dry bool) {
		if _, err := pool.Exec(ctx, `INSERT INTO core.submissions (task_id, user_id, status, dry_run) VALUES ($1,$2,$3,$4)`, task, user, status, dry); err != nil {
			t.Fatal(err)
		}
	}

	u1, u2, u3 := newUser(1), newUser(2), newUser(3)
	none, one, two, twoToo, dryOnly := newTask(1), newTask(2), newTask(3), newTask(4), newTask(5)
	sub(one, u1, "passed", false)
	sub(one, u1, "passed", false) // тот же пользователь дважды — один решивший
	sub(two, u1, "passed", false)
	sub(two, u2, "passed", false)
	sub(two, u3, "failed", false)
	sub(twoToo, u2, "passed", false)
	sub(twoToo, u3, "passed", false)
	sub(dryOnly, u1, "passed", true) // пробный — не решение
	sub(dryOnly, u2, "failed", false)
	sub(none, u3, "manual_review", false)

	// Исходный порядок (как отдал бы tasks «по уровню»): twoToo раньше two.
	ids := []int64{none, dryOnly, twoToo, one, two}
	want := []int64{twoToo, two, one, none, dryOnly}
	all, err := r.PageBySolvers(ctx, ids, 0, 100)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(all, want) {
		t.Errorf("порядок: %v, ожидали %v", all, want)
	}
	var paged []int64
	for offset := 0; offset < len(ids); offset += 2 {
		page, err := r.PageBySolvers(ctx, ids, offset, 2)
		if err != nil {
			t.Fatal(err)
		}
		paged = append(paged, page...)
	}
	if !slices.Equal(paged, want) {
		t.Errorf("постранично: %v, ожидали %v", paged, want)
	}
	if empty, err := r.PageBySolvers(ctx, ids, 10, 2); err != nil || empty == nil || len(empty) != 0 {
		t.Errorf("за концом — пустой срез, не nil: %v, %v", empty, err)
	}

	sets := func(user int64) (solved, attempted []int64) {
		t.Helper()
		solved, attempted, err := r.ViewerTaskSets(ctx, user)
		if err != nil {
			t.Fatal(err)
		}
		slices.Sort(solved)
		slices.Sort(attempted)
		return solved, attempted
	}
	sorted := func(v ...int64) []int64 { slices.Sort(v); return v }
	// u1: решил one и two; по dryOnly только пробный — задача не начата.
	if s, a := sets(u1); !slices.Equal(s, sorted(one, two)) || len(a) != 0 || a == nil {
		t.Errorf("u1: решённые %v, начатые %v", s, a)
	}
	// u3: two провалил, none на ручной проверке — начаты; twoToo решил.
	if s, a := sets(u3); !slices.Equal(s, sorted(twoToo)) || !slices.Equal(a, sorted(two, none)) {
		t.Errorf("u3: решённые %v, начатые %v", s, a)
	}
	// Пользователь без сабмитов — пустые срезы, не nil.
	if s, a := sets(newUser(4)); s == nil || a == nil || len(s)+len(a) != 0 {
		t.Errorf("без сабмитов: %v, %v", s, a)
	}
}
