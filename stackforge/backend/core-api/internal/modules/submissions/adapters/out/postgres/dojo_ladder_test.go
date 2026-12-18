package postgres

import (
	"context"
	"sort"
	"testing"

	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db/dbtest"
)

// Лестница очков додзё одним запросом совпадает с прежним расчётом "по
// пользователю": сумма очков РАЗНЫХ пройденных задач (повтор зачёта и
// пробный запуск не добавляют), неудачные попытки не в счёт, при равенстве
// очков — по id; задача без очков (удалена) в "решено" считается, в очки —
// нет. Верх режется по limit, своя строка приходит отдельно с настоящим
// местом, total — все участники суженной лестницы.
func TestDojoLadderPageMatchesPerUserFormula(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	r := NewRepository(pool)

	users := make([]int64, 6)
	for i := range users {
		users[i] = dbtest.User(t, pool)
	}
	tasks := make([]int64, 5)
	for i := range tasks {
		tasks[i] = dbtest.Task(t, pool)
	}
	// Очки задач (в жизни их даёт tasks по сложности); tasks[4] в карте нет —
	// как задача, которой уже нет.
	points := map[int64]int{tasks[0]: 2, tasks[1]: 5, tasks[2]: 10, tasks[3]: 20}

	sub := func(user, task int64, status string, dry bool) {
		t.Helper()
		if _, err := pool.Exec(ctx, `INSERT INTO core.submissions (task_id, user_id, status, dry_run) VALUES ($1,$2,$3,$4)`, task, user, status, dry); err != nil {
			t.Fatal(err)
		}
	}
	u := users
	// u0: 2+5 = 7, три зачёта одной задачи — одна задача.
	sub(u[0], tasks[0], "passed", false)
	sub(u[0], tasks[0], "passed", false)
	sub(u[0], tasks[1], "passed", false)
	sub(u[0], tasks[3], "failed", false)
	// u1: 7 — ничья с u0 (id больше — ниже), плюс задача без очков: решено 3.
	sub(u[1], tasks[1], "passed", false)
	sub(u[1], tasks[0], "passed", false)
	sub(u[1], tasks[4], "passed", false)
	// u2: 20, пробный запуск задачи за 10 не считается.
	sub(u[2], tasks[3], "passed", false)
	sub(u[2], tasks[2], "passed", true)
	// u3: только пробные и неудачи — не в лестнице.
	sub(u[3], tasks[3], "passed", true)
	sub(u[3], tasks[2], "failed", false)
	sub(u[3], tasks[1], "manual_review", false)
	// u4: 10+2 = 12.
	sub(u[4], tasks[2], "passed", false)
	sub(u[4], tasks[0], "passed", false)
	// u5: только задача без очков — в лестнице с нулём.
	sub(u[5], tasks[4], "passed", false)

	// Прежняя формула: по пользователю — разные пройденные задачи и сумма их
	// очков, затем сортировка очки↓, id↑.
	type row struct {
		user           int64
		points, solved int
	}
	var want []row
	for _, uid := range users {
		ids, err := r.ListAllDistinctPassedTaskIDs(ctx, uid)
		if err != nil {
			t.Fatal(err)
		}
		if len(ids) == 0 {
			continue
		}
		p := 0
		for _, id := range ids {
			p += points[id]
		}
		want = append(want, row{uid, p, len(ids)})
	}
	sort.SliceStable(want, func(i, j int) bool {
		if want[i].points != want[j].points {
			return want[i].points > want[j].points
		}
		return want[i].user < want[j].user
	})
	if len(want) != 5 {
		t.Fatalf("в лестнице ожидали 5 участников, по прежней формуле %d", len(want))
	}

	got, err := r.DojoLadderPage(ctx, users, points, u[3], 100)
	if err != nil {
		t.Fatal(err)
	}
	if got.Total != len(want) || len(got.Items) != len(want) {
		t.Fatalf("total=%d, строк %d; ожидали %d", got.Total, len(got.Items), len(want))
	}
	for i, w := range want {
		g := got.Items[i]
		if g.UserID != w.user || g.Points != w.points || g.Solved != w.solved || g.Place != i+1 {
			t.Errorf("место %d: получили %+v, ожидали %+v", i+1, g, w)
		}
	}
	if got.Me != nil {
		t.Errorf("у не решившего ни одной задачи своей строки нет, получили %+v", got.Me)
	}
	// Конкретные ожидания — чтобы тест не совпадал сам с собой вслепую.
	if got.Items[0].UserID != u[2] || got.Items[1].UserID != u[4] || got.Items[2].UserID != u[0] || got.Items[3].UserID != u[1] || got.Items[4].UserID != u[5] {
		t.Errorf("порядок: %+v", got.Items)
	}
	if got.Items[3].Solved != 3 || got.Items[3].Points != 7 {
		t.Errorf("у u1 задача без очков считается в решённые, но не в очки: %+v", got.Items[3])
	}

	// Верх из двух, своя строка — за его пределами, с настоящим местом.
	top, err := r.DojoLadderPage(ctx, users, points, u[1], 2)
	if err != nil {
		t.Fatal(err)
	}
	if top.Total != 5 || len(top.Items) != 2 || top.Items[0].UserID != u[2] || top.Items[1].UserID != u[4] {
		t.Fatalf("верх из двух: total=%d, %+v", top.Total, top.Items)
	}
	if top.Me == nil || top.Me.UserID != u[1] || top.Me.Place != 4 || top.Me.Points != 7 || top.Me.Solved != 3 {
		t.Errorf("своя строка вне верха: %+v", top.Me)
	}

	// Своя строка внутри верха — та же, что в Items.
	in, err := r.DojoLadderPage(ctx, users, points, u[4], 2)
	if err != nil {
		t.Fatal(err)
	}
	if in.Me == nil || in.Me.Place != 2 || len(in.Items) != 2 {
		t.Errorf("своя строка внутри верха: me=%+v, items=%+v", in.Me, in.Items)
	}

	// Суженная лестница ("моя группа") — места внутри набора.
	group, err := r.DojoLadderPage(ctx, []int64{u[0], u[1], u[3]}, points, u[1], 10)
	if err != nil {
		t.Fatal(err)
	}
	if group.Total != 2 || len(group.Items) != 2 || group.Items[0].UserID != u[0] || group.Me == nil || group.Me.Place != 2 {
		t.Errorf("группа: total=%d, items=%+v, me=%+v", group.Total, group.Items, group.Me)
	}

	// Пустой набор — пустая лестница, Items не nil (в JSON — []).
	empty, err := r.DojoLadderPage(ctx, []int64{}, points, u[0], 10)
	if err != nil {
		t.Fatal(err)
	}
	if empty.Total != 0 || empty.Items == nil || len(empty.Items) != 0 || empty.Me != nil {
		t.Errorf("пустой набор: %+v", empty)
	}

	// Первый шаг — разные задачи, пройденные участниками набора.
	ids, err := r.ListDistinctPassedTaskIDsOf(ctx, []int64{u[0], u[2], u[3]})
	if err != nil {
		t.Fatal(err)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	wantIDs := []int64{tasks[0], tasks[1], tasks[3]}
	sort.Slice(wantIDs, func(i, j int) bool { return wantIDs[i] < wantIDs[j] })
	if len(ids) != 3 || ids[0] != wantIDs[0] || ids[1] != wantIDs[1] || ids[2] != wantIDs[2] {
		t.Errorf("пройденные задачи набора: получили %v, ожидали %v", ids, wantIDs)
	}
}

// Вся лестница (без фильтра) — те же места наших участников относительно
// друг друга, total не меньше их числа.
func TestDojoLadderPageWholeLadder(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	r := NewRepository(pool)
	a, b := dbtest.User(t, pool), dbtest.User(t, pool)
	task := dbtest.Task(t, pool)
	for _, uid := range []int64{a, b} {
		if _, err := pool.Exec(ctx, `INSERT INTO core.submissions (task_id, user_id, status, dry_run) VALUES ($1,$2,'passed',false)`, task, uid); err != nil {
			t.Fatal(err)
		}
	}
	page, err := r.DojoLadderPage(ctx, nil, map[int64]int{task: 1_000_000}, b, 1)
	if err != nil {
		t.Fatal(err)
	}
	if page.Total < 2 || page.Me == nil || page.Me.UserID != b {
		t.Fatalf("вся лестница: total=%d, me=%+v", page.Total, page.Me)
	}
	if len(page.Items) != 1 || page.Items[0].UserID != a || page.Me.Place != 2 {
		t.Errorf("при равных очках выше меньший id: items=%+v, me=%+v", page.Items, page.Me)
	}
}
