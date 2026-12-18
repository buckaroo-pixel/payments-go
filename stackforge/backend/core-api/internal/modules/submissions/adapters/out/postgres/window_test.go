package postgres

import (
	"context"
	"fmt"
	"os"
	"sort"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func testPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = "postgres://stackforge:stackforge@localhost:5432/stackforge?sslmode=disable"
	}
	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Skipf("нет подключения к Postgres (%v)", err)
	}
	if err := pool.Ping(context.Background()); err != nil {
		pool.Close()
		t.Skipf("Postgres недоступен (%v)", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

// Очки сезона — только за задачи, ВПЕРВЫЕ пройденные в окне: ветеран с
// большим карьерным тоталом не выигрывает месяц, повторное прохождение
// старой задачи в окно не попадает, пробные запуски не считаются.
func TestFirstPassedBetweenCountsOnlyNewInWindow(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	r := NewRepository(pool)
	tag := time.Now().UnixNano()

	newUser := func(name string) int64 {
		var id int64
		if err := pool.QueryRow(ctx, `INSERT INTO core.users (email, password_hash) VALUES ($1,'x') RETURNING id`, fmt.Sprintf("%s%d@win.test", name, tag)).Scan(&id); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM core.users WHERE id = $1`, id) })
		return id
	}
	newTask := func(n int) int64 {
		var id int64
		if err := pool.QueryRow(ctx, `INSERT INTO core.tasks (type, slug, title, description, difficulty, language_id, kyu_tier)
			VALUES ('code_judge',$1,'t','d','easy',71,8) RETURNING id`, fmt.Sprintf("win-%d-%d", tag, n)).Scan(&id); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM core.tasks WHERE id = $1`, id) })
		return id
	}
	sub := func(user, task int64, status string, dry bool, at time.Time) {
		if _, err := pool.Exec(ctx, `INSERT INTO core.submissions (task_id, user_id, status, dry_run, created_at) VALUES ($1,$2,$3,$4,$5)`, task, user, status, dry, at); err != nil {
			t.Fatal(err)
		}
	}

	veteran, novice := newUser("vet"), newUser("nov")
	t1, t2, t3, t4 := newTask(1), newTask(2), newTask(3), newTask(4)
	sep := func(d int) time.Time { return time.Date(2001, 9, d, 12, 0, 0, 0, time.UTC) }
	aug := time.Date(2001, 8, 10, 12, 0, 0, 0, time.UTC)

	sub(veteran, t1, "passed", false, aug)    // решено раньше окна
	sub(veteran, t2, "passed", false, aug)    // решено раньше окна
	sub(veteran, t1, "passed", false, sep(5)) // повтор старой задачи — не считается
	sub(veteran, t3, "passed", false, sep(6)) // новая в окне — считается
	sub(novice, t1, "failed", false, sep(3))  // не прошёл — не считается
	sub(novice, t1, "passed", false, sep(7))  // впервые в окне
	sub(novice, t2, "passed", false, sep(8))  // впервые в окне
	sub(novice, t4, "passed", true, sep(9))   // пробный запуск — не считается

	got, err := r.ListFirstPassedTaskIDsByUserBetween(ctx, time.Date(2001, 9, 1, 0, 0, 0, 0, time.UTC), time.Date(2001, 10, 1, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	ids := func(u int64) []int64 {
		s := got[u]
		sort.Slice(s, func(i, j int) bool { return s[i] < s[j] })
		return s
	}
	if v := ids(veteran); len(v) != 1 || v[0] != t3 {
		t.Errorf("у ветерана в окне одна новая задача %d, получили %v", t3, v)
	}
	if n := ids(novice); len(n) != 2 || n[0] != t1 || n[1] != t2 {
		t.Errorf("у новичка две новые задачи %d,%d, получили %v", t1, t2, n)
	}

	// Поштучная версия того же окна — те же задачи, с моментом первого
	// прохождения, по времени.
	passes, err := r.ListFirstPassesBetween(ctx, time.Date(2001, 9, 1, 0, 0, 0, 0, time.UTC), time.Date(2001, 10, 1, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	type pass struct {
		user, task int64
		day        int
	}
	var mine []pass
	for _, p := range passes {
		if p.UserID == veteran || p.UserID == novice {
			mine = append(mine, pass{p.UserID, p.TaskID, p.At.UTC().Day()})
		}
	}
	want := []pass{{veteran, t3, 6}, {novice, t1, 7}, {novice, t2, 8}}
	if len(mine) != len(want) {
		t.Fatalf("первые прохождения в окне: ожидали %v, получили %v", want, mine)
	}
	for i := range want {
		if mine[i] != want[i] {
			t.Errorf("первые прохождения по времени: ожидали %v, получили %v", want, mine)
			break
		}
	}
}

// Контрольный прогон считается, только если он завершён и сделан после
// последнего изменения задачи: pending не "упал", старый прогон не про
// новый чекер.
func TestLatestControlRunFinishedAndAfterSince(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	r := NewRepository(pool)
	tag := time.Now().UnixNano()

	var userID, taskID int64
	if err := pool.QueryRow(ctx, `INSERT INTO core.users (email, password_hash) VALUES ($1,'x') RETURNING id`, fmt.Sprintf("cr%d@win.test", tag)).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM core.users WHERE id = $1`, userID) })
	if err := pool.QueryRow(ctx, `INSERT INTO core.tasks (type, slug, title, description, difficulty, language_id, kyu_tier)
		VALUES ('code_judge',$1,'t','d','easy',71,8) RETURNING id`, fmt.Sprintf("cr-%d", tag)).Scan(&taskID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM core.tasks WHERE id = $1`, taskID) })
	run := func(kind, status string, at time.Time) {
		if _, err := pool.Exec(ctx, `INSERT INTO core.submissions (task_id, user_id, status, dry_run, control_run_kind, created_at) VALUES ($1,$2,$3,true,$4,$5)`, taskID, userID, status, kind, at); err != nil {
			t.Fatal(err)
		}
	}
	edit := time.Date(2001, 5, 10, 12, 0, 0, 0, time.UTC)

	run("empty", "failed", edit.Add(-time.Hour)) // до правки — не считается
	if _, found, _ := r.LatestControlRun(ctx, taskID, "empty", edit); found {
		t.Error("прогон до последнего изменения задачи не должен считаться")
	}
	run("empty", "pending", edit.Add(time.Hour)) // ещё выполняется
	if _, found, _ := r.LatestControlRun(ctx, taskID, "empty", edit); found {
		t.Error("незавершённый прогон не должен считаться ни прошедшим, ни упавшим")
	}
	run("empty", "failed", edit.Add(2*time.Hour))
	if passed, found, _ := r.LatestControlRun(ctx, taskID, "empty", edit); !found || passed {
		t.Errorf("завершённый упавший прогон после правки: found=%v passed=%v", found, passed)
	}
}
