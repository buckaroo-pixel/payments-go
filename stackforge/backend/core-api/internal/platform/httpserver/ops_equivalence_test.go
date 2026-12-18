package httpserver

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/composition"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/config"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db/dbtest"
)

// Тесты равносильности: новый путь (агрегаты в SQL, batch-запросы) против
// прежнего расчёта (legacy_reference_test.go и прежние вызовы Summary/Roster
// на каждый поток) на одних и тех же данных в настоящем Postgres.
//
// Расчёты по всему каталогу (тревоги, прогресс по ветке) видят и строки
// параллельно идущих тестов других пакетов, поэтому сравнение повторяется:
// засчитывается попытка, в которой эталон до и после нового расчёта
// совпал (данные между ними не менялись), и падает тест, только если
// ни в одной такой попытке новый путь с эталоном не совпал.

func opsServices(t *testing.T) (*composition.Services, *pgxpool.Pool) {
	t.Helper()
	pool := dbtest.Pool(t)
	// Redis этим расчётам не нужен; клиент ленивый и никуда не ходит.
	rdb := redis.NewClient(&redis.Options{Addr: "127.0.0.1:1"})
	t.Cleanup(func() { _ = rdb.Close() })
	return composition.Build(&config.Config{}, pool, rdb), pool
}

// opsSeed — строки, которые тест заводит напрямую SQL-ом и удаляет в конце.
type opsSeed struct {
	t    *testing.T
	pool *pgxpool.Pool
	ctx  context.Context
}

func (s opsSeed) id(query string, args ...any) int64 {
	s.t.Helper()
	var id int64
	if err := s.pool.QueryRow(s.ctx, query, args...).Scan(&id); err != nil {
		s.t.Fatalf("сид: %v\n%s", err, query)
	}
	return id
}

func (s opsSeed) exec(query string, args ...any) {
	s.t.Helper()
	if _, err := s.pool.Exec(s.ctx, query, args...); err != nil {
		s.t.Fatalf("сид: %v\n%s", err, query)
	}
}

func (s opsSeed) cleanup(table string, id int64) {
	s.t.Cleanup(func() { _, _ = s.pool.Exec(context.Background(), "DELETE FROM core."+table+" WHERE id = $1", id) })
}

func (s opsSeed) user(lastSeen *time.Time) int64 {
	id := dbtest.User(s.t, s.pool)
	if lastSeen != nil {
		s.exec(`UPDATE core.users SET last_seen_at = $2 WHERE id = $1`, id, *lastSeen)
	}
	return id
}

// task — задача курса (courseID != 0) или миссия; checkMode только у ssh_sandbox.
func (s opsSeed) task(courseID int64, taskType string, kyu, dan *int, verified bool, checkMode *string) int64 {
	var course *int64
	if courseID != 0 {
		course = &courseID
	}
	var verifiedAt *time.Time
	if verified {
		now := time.Now()
		verifiedAt = &now
	}
	id := s.id(`INSERT INTO core.tasks (course_id, type, slug, title, difficulty, kyu_tier, dan_tier, verified_at, check_mode)
		VALUES ($1, $2, $3, $3, 'easy', $4, $5, $6, $7) RETURNING id`,
		course, taskType, dbtest.Unique("ops-task"), kyu, dan, verifiedAt, checkMode)
	s.cleanup("tasks", id)
	return id
}

func (s opsSeed) testCase(taskID int64) int64 {
	return s.id(`INSERT INTO core.test_cases (task_id, expected_output) VALUES ($1, 'x') RETURNING id`, taskID)
}

// result — результат одного теста: по test_case_id (code_judge) или по имени (ssh_sandbox).
type result struct {
	testCaseID *int64
	name       string
	passed     bool
}

func (s opsSeed) submission(taskID, userID int64, status string, dryRun bool, at time.Time, results ...result) int64 {
	id := s.id(`INSERT INTO core.submissions (task_id, user_id, status, dry_run, created_at) VALUES ($1, $2, $3, $4, $5) RETURNING id`,
		taskID, userID, status, dryRun, at)
	for i, r := range results {
		s.exec(`INSERT INTO core.submission_test_results (submission_id, test_case_id, name, passed, position) VALUES ($1, $2, $3, $4, $5)`,
			id, r.testCaseID, r.name, r.passed, i)
	}
	return id
}

func (s opsSeed) enroll(userID, courseID int64, progress int) {
	s.exec(`INSERT INTO core.enrollments (user_id, course_id, progress) VALUES ($1, $2, $3)`, userID, courseID, progress)
}

func (s opsSeed) group(courseID, ownerID int64, members ...int64) int64 {
	id := s.id(`INSERT INTO core.groups (name, institution, term, course_id, owner_id) VALUES ($1, $2, 'осень', $3, $4) RETURNING id`,
		dbtest.Unique("поток"), dbtest.Unique("вуз"), courseID, ownerID)
	s.cleanup("groups", id)
	for _, m := range members {
		s.exec(`INSERT INTO core.group_members (group_id, user_id) VALUES ($1, $2)`, id, m)
	}
	return id
}

func (s opsSeed) lesson(courseID int64) {
	id := s.id(`INSERT INTO core.lessons (course_id, slug, title) VALUES ($1, $2, 'урок') RETURNING id`, courseID, dbtest.Unique("ops-lesson"))
	s.cleanup("lessons", id)
}

func ptr[T any](v T) *T { return &v }

// TestOpsGroupDigestsMatchRoster — сводка потоков (groups.Digests) против
// прежнего Summary + Roster на каждый поток, на наборе участников, где
// сходятся все ветки правила «внимание».
func TestOpsGroupDigestsMatchRoster(t *testing.T) {
	svc, pool := opsServices(t)
	ctx := context.Background()
	s := opsSeed{t: t, pool: pool, ctx: ctx}
	now := time.Now()
	recent, longAgo, veryLongAgo := now.Add(-2*24*time.Hour), now.Add(-10*24*time.Hour), now.Add(-20*24*time.Hour)

	courseA, courseB := dbtest.Course(t, pool), dbtest.Course(t, pool)
	a1 := s.task(courseA, "code_judge", ptr(5), nil, true, nil)
	a2 := s.task(courseA, "code_judge", ptr(5), nil, true, nil)
	b1 := s.task(courseB, "ssh_sandbox", ptr(6), nil, true, ptr("auto"))
	tc1, tc2 := s.testCase(a1), s.testCase(a1)
	failTC1 := []result{{testCaseID: &tc1, name: "первый", passed: false}, {testCaseID: &tc2, name: "второй", passed: true}}
	passAll := []result{{testCaseID: &tc1, name: "первый", passed: true}, {testCaseID: &tc2, name: "второй", passed: true}}
	at := func(minutesAgo int) time.Time { return now.Add(-time.Duration(minutesAgo) * time.Minute) }

	owner := s.user(nil)
	// u1 — застрял на a1: три подряд провала одного теста за неделю.
	u1 := s.user(&recent)
	s.enroll(u1, courseA, 40)
	for i := 1; i <= 3; i++ {
		s.submission(a1, u1, "failed", false, at(i), failTC1...)
	}
	// u2 — не заходил 10 дней при незаконченном курсе.
	u2 := s.user(&longAgo)
	s.enroll(u2, courseA, 30)
	// u3 — не заходил 20 дней, но курс пройден: не тревога.
	u3 := s.user(&veryLongAgo)
	s.enroll(u3, courseA, 100)
	// u4 — не записан на курс и ни разу не входил: прогресс 0, без тревоги.
	u4 := s.user(nil)
	// u5 — в двух потоках разных курсов, застрял только на задаче курса B
	// (ssh_sandbox, ключ теста — имя): тревога только во втором потоке.
	u5 := s.user(&recent)
	s.enroll(u5, courseA, 50)
	s.enroll(u5, courseB, 20)
	for i := 1; i <= 3; i++ {
		s.submission(b1, u5, "failed", false, at(i), result{name: "nginx слушает 80", passed: false})
	}
	// u6 — среди трёх последних один прошёл тест, и ещё один провал старше недели: не застрял.
	u6 := s.user(&recent)
	s.enroll(u6, courseA, 10)
	s.submission(a1, u6, "failed", false, at(1), failTC1...)
	s.submission(a1, u6, "passed", false, at(2), passAll...)
	s.submission(a1, u6, "failed", false, at(3), failTC1...)
	s.submission(a2, u6, "failed", false, at(1), failTC1...)
	s.submission(a2, u6, "failed", false, at(2), failTC1...)
	s.submission(a2, u6, "failed", false, now.Add(-8*24*time.Hour), failTC1...)
	// u7 — провалы только пробными запусками: не в счёт.
	u7 := s.user(&recent)
	s.enroll(u7, courseA, 10)
	for i := 1; i <= 3; i++ {
		s.submission(a1, u7, "failed", true, at(i), failTC1...)
	}
	// u8 — три последних провала, более старый зачёт за окном: застрял.
	u8 := s.user(&recent)
	s.enroll(u8, courseA, 70)
	s.submission(a1, u8, "passed", false, at(10), passAll...)
	for i := 1; i <= 3; i++ {
		s.submission(a1, u8, "failed", false, at(i), failTC1...)
	}
	// u9 — сабмиты без единого результата теста (ошибка компиляции) из
	// окна исключаются: три провала с результатами за ними — застрял.
	u9 := s.user(&recent)
	s.enroll(u9, courseA, 20)
	s.submission(a1, u9, "failed", false, at(1))
	s.submission(a1, u9, "failed", false, at(2))
	for i := 3; i <= 5; i++ {
		s.submission(a1, u9, "failed", false, at(i), failTC1...)
	}
	// u10 — только два провала: окно неполное, не застрял.
	u10 := s.user(&recent)
	s.enroll(u10, courseA, 20)
	s.submission(a1, u10, "failed", false, at(1), failTC1...)
	s.submission(a1, u10, "failed", false, at(2), failTC1...)

	g1 := s.group(courseA, owner, u1, u2, u3, u4, u5, u6, u7, u8, u9, u10)
	g2 := s.group(courseB, owner, u5, u2)
	g3 := s.group(courseA, owner)

	groupsQry := svc.Groups.Query
	seeded := map[int64]bool{g1: true, g2: true, g3: true}
	all, err := groupsQry.List(ctx, owner, true, "")
	if err != nil {
		t.Fatal(err)
	}
	page := all[:0:0]
	for _, g := range all {
		if seeded[g.ID()] {
			page = append(page, g)
		}
	}
	if len(page) != len(seeded) {
		t.Fatalf("засеянные потоки не нашлись: %d из %d", len(page), len(seeded))
	}

	digests, err := groupsQry.Digests(ctx, owner, true, page)
	if err != nil {
		t.Fatal(err)
	}
	for _, g := range page {
		summary, err := groupsQry.Summary(ctx, owner, true, g.ID())
		if err != nil {
			t.Fatal(err)
		}
		roster, err := groupsQry.Roster(ctx, owner, true, g.ID())
		if err != nil {
			t.Fatal(err)
		}
		attention := 0
		for _, e := range roster {
			if e.Attention != nil {
				attention++
			}
		}
		got := digests[g.ID()]
		if got.AverageProgress != summary.AverageProgress || got.AttentionCount != attention {
			t.Errorf("поток %d: Digests = %+v, прежний расчёт — прогресс %d, внимание %d", g.ID(), got, summary.AverageProgress, attention)
		}
	}

	// Ожидания прописаны и явно — чтобы тест не прошёл на двух одинаково
	// неверных расчётах.
	want := map[int64]struct{ avg, attention int }{
		g1: {(40 + 30 + 100 + 0 + 50 + 10 + 10 + 70 + 20 + 20) / 10, 4}, // u1, u2, u8, u9
		g2: {(20 + 0) / 2, 2},                                           // u5 застрял, u2 не заходил (на B не записан — прогресс 0)
		g3: {0, 0},
	}
	for id, w := range want {
		if d := digests[id]; d.AverageProgress != w.avg || d.AttentionCount != w.attention {
			t.Errorf("поток %d: %+v, ожидали прогресс %d, внимание %d", id, d, w.avg, w.attention)
		}
	}

	// Детектор застревания: пары одним запросом против StuckOn по каждой паре.
	users := []int64{u1, u2, u3, u4, u5, u6, u7, u8, u9, u10}
	tasks := []int64{a1, a2, b1}
	pairs, err := svc.Submissions.Query.StuckPairs(ctx, users, tasks)
	if err != nil {
		t.Fatal(err)
	}
	stuck := make(map[[2]int64]bool, len(pairs))
	for _, p := range pairs {
		stuck[[2]int64{p.UserID, p.TaskID}] = true
	}
	for _, u := range users {
		for _, task := range tasks {
			one, err := svc.Submissions.Query.StuckOn(ctx, u, task)
			if err != nil {
				t.Fatal(err)
			}
			if (one != nil) != stuck[[2]int64{u, task}] {
				t.Errorf("пара (%d, %d): StuckOn = %+v, StuckPairs = %v", u, task, one, stuck[[2]int64{u, task}])
			}
		}
	}
}

// TestOpsGroupsPage — keyset-страницы потоков покрывают все потоки ровно
// по разу, по убыванию id.
func TestOpsGroupsPage(t *testing.T) {
	svc, pool := opsServices(t)
	ctx := context.Background()
	s := opsSeed{t: t, pool: pool, ctx: ctx}
	course := dbtest.Course(t, pool)
	owner := s.user(nil)
	seeded := map[int64]bool{}
	for range 5 {
		seeded[s.group(course, owner)] = true
	}

	seen := map[int64]bool{}
	var cursor, prev int64
	for {
		page, total, err := svc.Groups.Query.ListAllPage(ctx, 2, cursor)
		if err != nil {
			t.Fatal(err)
		}
		if total < len(seeded) {
			t.Fatalf("всего потоков %d, засеяно %d", total, len(seeded))
		}
		for _, g := range page {
			if seen[g.ID()] {
				t.Fatalf("поток %d попал на две страницы", g.ID())
			}
			if prev != 0 && g.ID() >= prev {
				t.Fatalf("порядок не по убыванию id: %d после %d", g.ID(), prev)
			}
			seen[g.ID()], prev = true, g.ID()
		}
		if len(page) < 2 {
			break
		}
		cursor = page[len(page)-1].ID()
	}
	for id := range seeded {
		if !seen[id] {
			t.Errorf("поток %d не попал ни на одну страницу", id)
		}
	}
}

// TestOpsCatalogAlertsMatchLegacy — тревоги каталога из SQL против
// прежнего расчёта по всем задачам в Go.
func TestOpsCatalogAlertsMatchLegacy(t *testing.T) {
	svc, pool := opsServices(t)
	ctx := context.Background()
	s := opsSeed{t: t, pool: pool, ctx: ctx}
	now := time.Now()
	tasksQry, subsQry := svc.Tasks.Query, svc.Submissions.Query

	// no_checker: code_judge без тест-кейсов и с ними, ssh_sandbox auto;
	// ssh_sandbox manual проверки не требует, проверенная — в порядке.
	noTests := s.task(0, "code_judge", ptr(4), nil, false, nil)
	withTests := s.task(0, "code_judge", nil, ptr(2), false, nil)
	s.testCase(withTests)
	sandboxAuto := s.task(0, "ssh_sandbox", nil, nil, false, ptr("auto"))
	sandboxManual := s.task(0, "ssh_sandbox", ptr(4), nil, false, ptr("manual"))
	s.task(0, "code_judge", ptr(4), nil, true, nil)

	// low_success_rate: шесть проверенных задач одного тира с процентами
	// 40, 50, 60, 70, 100 и 5 (чётная выборка: медиана — среднее двух
	// средних, 55; у последней резко ниже), плюс шум, который в процент не
	// идёт: пробные запуски, pending, manual_review.
	student := s.user(nil)
	rates := [][2]int{{2, 5}, {1, 2}, {3, 5}, {7, 10}, {1, 1}, {1, 20}}
	var low int64
	for i, r := range rates {
		id := s.task(0, "code_judge", ptr(3), nil, true, nil)
		for k := 0; k < r[1]; k++ {
			status := "failed"
			if k < r[0] {
				status = "passed"
			}
			s.submission(id, student, status, false, now)
		}
		s.submission(id, student, "passed", true, now)
		s.submission(id, student, "pending", false, now)
		s.submission(id, student, "manual_review", false, now)
		if i == len(rates)-1 {
			low = id
		}
	}
	// Решений нет — в выборку тира не входит (только проваленные сдачи).
	unsolved := s.task(0, "code_judge", ptr(3), nil, true, nil)
	s.submission(unsolved, student, "failed", false, now)

	legacy := func() []opsCatalogAlertDTO {
		all, err := tasksQry.ListAll(ctx)
		if err != nil {
			t.Fatal(err)
		}
		ids := make([]int64, len(all))
		for i, task := range all {
			ids[i] = task.ID()
		}
		stats, err := subsQry.TaskStatsBatch(ctx, ids)
		if err != nil {
			t.Fatal(err)
		}
		counts, err := tasksQry.TestCaseCountsBatch(ctx, ids)
		if err != nil {
			t.Fatal(err)
		}
		return legacyCatalogAlerts(all, stats, counts)
	}

	var got, want []opsCatalogAlertDTO
	var noChecker, total int
	matched, stable := false, false
	for attempt := 0; attempt < 5 && !matched; attempt++ {
		before := legacy()
		var err error
		got, noChecker, total, err = catalogAlerts(ctx, tasksQry, subsQry, 1_000_000)
		if err != nil {
			t.Fatal(err)
		}
		after := legacy()
		if !reflect.DeepEqual(before, after) {
			continue // каталог менялся параллельными тестами — повтор
		}
		stable = true
		want = before
		wantNoChecker := 0
		for _, a := range want {
			if a.Kind == "no_checker" {
				wantNoChecker++
			}
		}
		matched = reflect.DeepEqual(got, want) && noChecker == wantNoChecker && total == len(want)
	}
	if !stable {
		t.Skip("каталог менялся параллельными тестами во всех попытках — сравнивать не с чем")
	}
	if !matched {
		t.Fatalf("тревоги разошлись с прежним расчётом:\nновые (no_checker=%d, всего=%d): %+v\nпрежние: %+v", noChecker, total, got, want)
	}

	kinds := map[int64]string{}
	details := map[int64]string{}
	for _, a := range got {
		kinds[a.TaskID], details[a.TaskID] = a.Kind, a.Detail
	}
	for id, kind := range map[int64]string{noTests: "no_checker", withTests: "no_checker", sandboxAuto: "no_checker", low: "low_success_rate"} {
		if kinds[id] != kind {
			t.Errorf("задача %d: вид %q, ожидали %q", id, kinds[id], kind)
		}
	}
	if kinds[sandboxManual] != "" || kinds[unsolved] != "" {
		t.Errorf("лишняя тревога: manual=%q, без решений=%q", kinds[sandboxManual], kinds[unsolved])
	}
	if details[low] != "сдают 5%, у задач 3 кю обычно 55%" {
		t.Errorf("формулировка low_success_rate: %q", details[low])
	}
	if details[noTests] != "нет тест-кейсов — прогонять код не по чему" || details[withTests] != "не прошла контрольные прогоны" {
		t.Errorf("формулировки no_checker: %q / %q", details[noTests], details[withTests])
	}

	// Потолок: первые limit тревог в том же порядке, итоги — по всем. Сравнение
	// считается только на неизменном каталоге: полный список до и после
	// совпал; если тесты рядом меняют каталог все попытки — пропуск, не отказ.
	for attempt := 0; attempt < 5; attempt++ {
		fullBefore, _, _, err := catalogAlerts(ctx, tasksQry, subsQry, 1_000_000)
		if err != nil {
			t.Fatal(err)
		}
		capped, cappedNoChecker, cappedTotal, err := catalogAlerts(ctx, tasksQry, subsQry, 3)
		if err != nil {
			t.Fatal(err)
		}
		full, fullNoChecker, fullTotal, err := catalogAlerts(ctx, tasksQry, subsQry, 1_000_000)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(fullBefore, full) {
			continue
		}
		if len(full) < 3 || !reflect.DeepEqual(capped, full[:3]) || cappedNoChecker != fullNoChecker || cappedTotal != fullTotal {
			t.Fatal("список с потолком — не начало полного списка или итоги разошлись")
		}
		return
	}
	t.Skip("каталог менялся параллельными тестами во всех попытках — сравнивать не с чем")
}

// TestOpsBranchProgressMatchesLegacy — процент по ветке из агрегата по
// тирам против прежнего перебора всего каталога.
func TestOpsBranchProgressMatchesLegacy(t *testing.T) {
	svc, pool := opsServices(t)
	ctx := context.Background()
	s := opsSeed{t: t, pool: pool, ctx: ctx}
	student := s.user(nil)
	now := time.Now()

	var solvedIDs []int64
	for i, spec := range []struct {
		taskType string
		kyu, dan *int
	}{
		{"code_judge", ptr(9), nil}, {"code_judge", ptr(1), nil}, {"code_judge", nil, ptr(2)},
		{"ssh_sandbox", ptr(5), nil}, {"ssh_sandbox", nil, nil}, {"code_judge", nil, nil},
		{"ssh_sandbox", nil, ptr(6)}, {"code_judge", ptr(10), nil},
	} {
		id := s.task(0, spec.taskType, spec.kyu, spec.dan, true, ptr("auto"))
		if i%2 == 0 {
			s.submission(id, student, "passed", false, now)
			solvedIDs = append(solvedIDs, id)
		}
	}
	// Пробный зачёт решённой задачу не делает.
	dry := s.task(0, "code_judge", ptr(9), nil, true, nil)
	s.submission(dry, student, "passed", true, now)

	solved, err := svc.Submissions.Query.SolvedTaskIDs(ctx, student)
	if err != nil {
		t.Fatal(err)
	}
	if len(solved) != len(solvedIDs) {
		t.Fatalf("решённые задачи: %v, ожидали %v", solved, solvedIDs)
	}
	solvedSet := make(map[int64]bool, len(solved))
	for _, id := range solved {
		solvedSet[id] = true
	}

	for _, rank := range []struct {
		kyu int
		dan *int
	}{{10, nil}, {5, nil}, {1, nil}, {1, ptr(3)}, {1, ptr(7)}} {
		matched := false
		var got, want []branchProgressDTO
		for attempt := 0; attempt < 5 && !matched; attempt++ {
			all, err := svc.Tasks.Query.ListAll(ctx)
			if err != nil {
				t.Fatal(err)
			}
			tiers, err := svc.Tasks.Query.CountTiers(ctx, solved)
			if err != nil {
				t.Fatal(err)
			}
			again, err := svc.Tasks.Query.ListAll(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if len(all) != len(again) {
				continue
			}
			got = computeBranchProgress(tiers, rank.kyu, rank.dan)
			want = legacyBranchProgress(all, solvedSet, rank.kyu, rank.dan)
			matched = reflect.DeepEqual(got, want)
		}
		if !matched {
			t.Errorf("ранг %d кю, дан %v: %+v, прежний расчёт %+v", rank.kyu, rank.dan, got, want)
		}
	}
}

// TestOpsCoursesOverviewCountsMatchLegacy — число уроков и задач курсов
// одним агрегатом против выгрузки уроков и задач каждого курса.
func TestOpsCoursesOverviewCountsMatchLegacy(t *testing.T) {
	svc, pool := opsServices(t)
	ctx := context.Background()
	s := opsSeed{t: t, pool: pool, ctx: ctx}

	empty, one, many := dbtest.Course(t, pool), dbtest.Course(t, pool), dbtest.Course(t, pool)
	s.lesson(one)
	s.task(one, "code_judge", nil, nil, true, nil)
	for range 3 {
		s.lesson(many)
		s.task(many, "ssh_sandbox", nil, nil, false, ptr("manual"))
	}
	s.task(many, "code_judge", nil, nil, false, nil)
	s.task(0, "code_judge", nil, nil, false, nil) // миссия вне курса ни в один курс не идёт

	courseIDs := []int64{empty, one, many}
	lessonCounts, err := svc.Lessons.Query.CountByCourses(ctx, courseIDs, true)
	if err != nil {
		t.Fatal(err)
	}
	taskCounts, err := svc.Tasks.Query.CountByCourses(ctx, courseIDs)
	if err != nil {
		t.Fatal(err)
	}
	want := map[int64][2]int{empty: {0, 0}, one: {1, 1}, many: {3, 4}}
	for _, id := range courseIDs {
		lessons, err := svc.Lessons.Query.ListByCourse(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		tasks, err := svc.Tasks.Query.ListByCourse(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		if lessonCounts[id] != len(lessons) || taskCounts[id] != len(tasks) {
			t.Errorf("курс %d: агрегат %d уроков / %d задач, прежний расчёт %d / %d", id, lessonCounts[id], taskCounts[id], len(lessons), len(tasks))
		}
		if w := want[id]; lessonCounts[id] != w[0] || taskCounts[id] != w[1] {
			t.Errorf("курс %d: %d уроков / %d задач, ожидали %d / %d", id, lessonCounts[id], taskCounts[id], w[0], w[1])
		}
	}
}
