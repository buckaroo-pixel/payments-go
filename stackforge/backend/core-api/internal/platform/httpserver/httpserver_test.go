package httpserver

import (
	"fmt"
	"testing"
	"time"

	submissionsport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/submissions/application/port"
	tasksport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/tasks/application/port"
	tasksdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/tasks/domain"
)

func TestMedian(t *testing.T) {
	if got := median([]int{1, 3, 2}); got != 2 {
		t.Errorf("нечётная выборка: median = %d, ожидали 2", got)
	}
	if got := median([]int{10, 20, 30, 40}); got != 25 {
		t.Errorf("чётная выборка: median = %d, ожидали 25", got)
	}
	if got := median([]int{7}); got != 7 {
		t.Errorf("одно значение: median = %d, ожидали 7", got)
	}
}

// kyuTask — задача не проверена (verified_at=nil), как и любая новая задача
// по-настоящему (см. Волна 2, Блок 4) — тесты, которым нужна "уже рабочая"
// задача, а не сам факт проверенности, зовут .Verify() явно (см. verifiedKyuTask).
func kyuTask(id int64, title string, kyu int) *tasksdomain.Task {
	languageID := 71
	task, err := tasksdomain.NewTask(tasksdomain.TypeCodeJudge, nil, tasksdomain.Draft{
		Slug: fmt.Sprintf("task-%d", id), Title: title, Description: "d",
		Difficulty: tasksdomain.DifficultyEasy, LanguageID: &languageID,
	})
	if err != nil {
		panic(err)
	}
	task.MarkPersisted(id, task.CreatedAt(), task.UpdatedAt())
	if err := task.SetTier(&kyu, nil); err != nil {
		panic(err)
	}
	return task
}

// verifiedKyuTask — то же самое, но уже прошла контрольные прогоны: для
// тестов low_success_rate, которым сам факт "нет чекера" не интересен и не
// должен примешиваться в результат.
func verifiedKyuTask(id int64, title string, kyu int) *tasksdomain.Task {
	task := kyuTask(id, title, kyu)
	if err := task.Verify(time.Now()); err != nil {
		panic(err)
	}
	return task
}

func TestComputeCatalogAlertsNoChecker(t *testing.T) {
	t1 := kyuTask(1, "без тест-кейсов", 5)
	tasks := []*tasksdomain.Task{t1}
	stats := map[int64]submissionsport.TaskStats{}
	testCaseCounts := map[int64]int{} // 1 отсутствует -> 0

	alerts := legacyCatalogAlerts(tasks, stats, testCaseCounts)
	if len(alerts) != 1 || alerts[0].Kind != "no_checker" || alerts[0].TaskID != 1 {
		t.Fatalf("ожидали один no_checker по задаче 1, получили %+v", alerts)
	}
}

func TestComputeCatalogAlertsLowSuccessRate(t *testing.T) {
	// 4 задачи одного тира (5 кю), у трёх — 40-60%, у одной — 5% (резко ниже медианы).
	tasks := []*tasksdomain.Task{
		verifiedKyuTask(1, "обычная A", 5),
		verifiedKyuTask(2, "обычная B", 5),
		verifiedKyuTask(3, "обычная C", 5),
		verifiedKyuTask(4, "подозрительная", 5),
	}
	testCaseCounts := map[int64]int{1: 3, 2: 3, 3: 3, 4: 3} // у всех есть тест-кейсы — no_checker не должен сработать
	stats := map[int64]submissionsport.TaskStats{
		1: {SolvedCount: 10, SuccessRatePct: 40},
		2: {SolvedCount: 10, SuccessRatePct: 50},
		3: {SolvedCount: 10, SuccessRatePct: 60},
		4: {SolvedCount: 10, SuccessRatePct: 5},
	}

	alerts := legacyCatalogAlerts(tasks, stats, testCaseCounts)
	if len(alerts) != 1 || alerts[0].Kind != "low_success_rate" || alerts[0].TaskID != 4 {
		t.Fatalf("ожидали один low_success_rate по задаче 4, получили %+v", alerts)
	}
}

func TestComputeCatalogAlertsSmallSampleSkipped(t *testing.T) {
	// Всего 2 задачи в тире — меньше minTierSample, медиана не считается.
	tasks := []*tasksdomain.Task{
		verifiedKyuTask(1, "первая", 5),
		verifiedKyuTask(2, "вторая", 5),
	}
	testCaseCounts := map[int64]int{1: 3, 2: 3}
	stats := map[int64]submissionsport.TaskStats{
		1: {SolvedCount: 10, SuccessRatePct: 90},
		2: {SolvedCount: 10, SuccessRatePct: 5},
	}

	alerts := legacyCatalogAlerts(tasks, stats, testCaseCounts)
	if len(alerts) != 0 {
		t.Fatalf("выборка меньше minTierSample не должна давать алертов, получили %+v", alerts)
	}
}

// TestComputeCatalogAlertsEmptyIsNotNil — регрессия: nil-срез сериализуется
// в JSON как null, а фронт безусловно зовёт .filter()/.map() на этом поле
// (см. widgets/ops-catalog-alerts) — без алертов должен вернуться "[]", не
// "null".
func TestComputeCatalogAlertsEmptyIsNotNil(t *testing.T) {
	alerts := legacyCatalogAlerts(nil, nil, nil)
	if alerts == nil {
		t.Fatal("legacyCatalogAlerts вернул nil — сериализуется в null, фронт упадёт на .filter()")
	}
	if len(alerts) != 0 {
		t.Fatalf("ожидали пустой срез, получили %+v", alerts)
	}
}

func TestComputeBranchProgressCountsSolvedAboveLevel(t *testing.T) {
	// Пользователь 9 кю: задача 8 кю выше его уровня и сама по себе
	// недоступна, но раз решена — входит и в "доступное", и в "решено".
	kyu8, kyu9 := 8, 9
	got := computeBranchProgress([]tasksport.TierCount{
		{Type: tasksdomain.TypeCodeJudge, KyuTier: &kyu8, Solved: true, Count: 1},
		{Type: tasksdomain.TypeCodeJudge, KyuTier: &kyu9, Count: 1},
	}, 9, nil)
	cj := got[0]
	if cj.Solved != 1 || cj.Available != 2 || cj.ProgressPct != 50 {
		t.Fatalf("code_judge: %+v, ожидали 1 из 2 · 50%%", cj)
	}
	if got[1].Available != 0 {
		t.Errorf("пустая ветка отдаётся с available=0: %+v", got[1])
	}
}

func TestComputeBranchProgressUnsolvedAboveLevelNotCounted(t *testing.T) {
	kyu8 := 8
	got := computeBranchProgress([]tasksport.TierCount{{Type: tasksdomain.TypeCodeJudge, KyuTier: &kyu8, Count: 3}}, 9, nil)
	if got[0].Available != 0 {
		t.Fatalf("нерешённая задача выше уровня в доступное не входит: %+v", got[0])
	}
}

// Строка агрегата весит столько задач, сколько в ней посчитано: две
// нерешённые задачи на уровне и одна решённая — 1 из 3.
func TestComputeBranchProgressWeighsRowsByCount(t *testing.T) {
	kyu9 := 9
	got := computeBranchProgress([]tasksport.TierCount{
		{Type: tasksdomain.TypeSSHSandbox, KyuTier: &kyu9, Count: 2},
		{Type: tasksdomain.TypeSSHSandbox, KyuTier: &kyu9, Solved: true, Count: 1},
	}, 9, nil)
	if sb := got[1]; sb.Solved != 1 || sb.Available != 3 || sb.ProgressPct != 33 {
		t.Fatalf("ssh_sandbox: %+v, ожидали 1 из 3 · 33%%", sb)
	}
}
