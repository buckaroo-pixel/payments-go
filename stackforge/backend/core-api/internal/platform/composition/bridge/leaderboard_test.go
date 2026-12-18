package bridge_test

import (
	"context"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/hiddentasks"
	"sort"
	"testing"
	"time"

	submissionspostgres "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/submissions/adapters/out/postgres"
	submissionsquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/submissions/application/query"
	taskspostgres "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/tasks/adapters/out/postgres"
	tasksquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/tasks/application/query"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/composition/bridge"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db/dbtest"
)

// Лидерборд очков додзё через настоящие submissions + tasks (очки — по
// сложности задачи) совпадает с прежним расчётом: для каждого решившего —
// DojoPointsAndSolved и отдельно очки по задачам целиком (GetMany, как
// считал старый мост), сортировка очки↓, id↑. Лестница "как было"
// (недельное движение) — те же очки одним вызовом tasks.
func TestDojoLeaderboardMatchesPerUserPoints(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	tq := tasksquery.NewService(taskspostgres.NewRepository(pool), nil)
	sq := submissionsquery.NewService(submissionspostgres.NewRepository(pool), bridge.NewSubmissionsTasks(tq, hiddentasks.Finder{}))

	newTask := func(difficulty string) int64 {
		id := dbtest.Task(t, pool)
		if _, err := pool.Exec(ctx, `UPDATE core.tasks SET difficulty = $2 WHERE id = $1`, id, difficulty); err != nil {
			t.Fatal(err)
		}
		return id
	}
	easy, medium, hard, expert := newTask("easy"), newTask("medium"), newTask("hard"), newTask("expert")
	users := make([]int64, 7)
	for i := range users {
		users[i] = dbtest.User(t, pool)
	}
	sub := func(user, task int64, status string, dry bool) {
		t.Helper()
		if _, err := pool.Exec(ctx, `INSERT INTO core.submissions (task_id, user_id, status, dry_run) VALUES ($1,$2,$3,$4)`, task, user, status, dry); err != nil {
			t.Fatal(err)
		}
	}
	u := users
	sub(u[0], easy, "passed", false)
	sub(u[0], medium, "passed", false) // 7
	sub(u[1], medium, "passed", false)
	sub(u[1], medium, "passed", false)
	sub(u[1], easy, "passed", false) // 7 — ничья с u0
	sub(u[2], expert, "passed", false)
	sub(u[2], hard, "passed", true) // 20, пробный не в счёт
	sub(u[3], expert, "passed", true)
	sub(u[3], hard, "failed", false) // не в лестнице
	sub(u[4], hard, "passed", false)
	sub(u[4], easy, "passed", false) // 12
	sub(u[5], expert, "passed", false)
	sub(u[5], hard, "passed", false)
	sub(u[5], medium, "passed", false)
	sub(u[5], easy, "passed", false) // 37
	sub(u[6], easy, "manual_review", false)

	type row struct {
		user           int64
		points, solved int
	}
	var want []row
	for _, uid := range users {
		points, solved, err := sq.DojoPointsAndSolved(ctx, uid)
		if err != nil {
			t.Fatal(err)
		}
		if solved == 0 {
			continue
		}
		// Очки прежним путём — задачи целиком и сложность каждой.
		ids, err := sq.SolvedTaskIDs(ctx, uid)
		if err != nil {
			t.Fatal(err)
		}
		list, err := tq.GetMany(ctx, ids)
		if err != nil {
			t.Fatal(err)
		}
		old := 0
		for _, task := range list {
			old += task.Difficulty().Points()
		}
		if old != points {
			t.Fatalf("очки пользователя %d: прежний путь %d, новый %d", uid, old, points)
		}
		want = append(want, row{uid, points, solved})
	}
	sort.SliceStable(want, func(i, j int) bool {
		if want[i].points != want[j].points {
			return want[i].points > want[j].points
		}
		return want[i].user < want[j].user
	})
	wantOrder := []int64{u[5], u[2], u[4], u[0], u[1]}
	if len(want) != len(wantOrder) {
		t.Fatalf("по прежней формуле в лестнице %d, ожидали %d", len(want), len(wantOrder))
	}
	for i := range wantOrder {
		if want[i].user != wantOrder[i] {
			t.Fatalf("прежняя формула дала порядок %+v", want)
		}
	}

	page, err := sq.DojoLeaderboard(ctx, users, u[1], 3)
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != len(want) || len(page.Items) != 3 {
		t.Fatalf("total=%d, строк %d", page.Total, len(page.Items))
	}
	for i, it := range page.Items {
		w := want[i]
		if it.UserID != w.user || it.Points != w.points || it.Solved != w.solved || it.Place != i+1 {
			t.Errorf("место %d: получили %+v, ожидали %+v", i+1, it, w)
		}
	}
	if page.Me == nil || page.Me.UserID != u[1] || page.Me.Place != 5 || page.Me.Points != 7 || page.Me.Solved != 2 {
		t.Errorf("своя строка: %+v", page.Me)
	}

	// Лестница "как было" на сейчас — те же очки и число задач.
	ladder, err := sq.LadderAsOf(ctx, time.Now().Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	byUser := map[int64]submissionsquery.LadderEntry{}
	for _, e := range ladder {
		byUser[e.UserID] = e
	}
	for _, w := range want {
		e, ok := byUser[w.user]
		if !ok || e.Points != w.points || e.Solved != w.solved {
			t.Errorf("лестница на момент для %d: %+v, ожидали %+v", w.user, e, w)
		}
	}
	if _, ok := byUser[u[3]]; ok {
		t.Errorf("только пробные и неудачи — не в лестнице на момент")
	}
}
