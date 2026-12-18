package command

import (
	"context"
	"testing"
	"time"

	tasksport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/tasks/application/port"
	tasksdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/tasks/domain"
)

// fakeTaskRepo — embeds tasksport.Repository (nil), переопределяет только
// FindTaskByID: Verify() при отклонении не доходит до tx/SaveTask, поэтому
// остального репозитория для этих тестов не нужно (тот же приём, что и у
// groups/application/command, fakeCourseReader).
type fakeTaskRepo struct {
	tasksport.Repository
	task *tasksdomain.Task
}

func (f *fakeTaskRepo) FindTaskByID(context.Context, int64) (*tasksdomain.Task, error) {
	return f.task, nil
}

type controlRunResult struct {
	passed, found bool
}

type fakeControlRuns struct {
	results map[string]controlRunResult
	since   time.Time
}

func (f *fakeControlRuns) LatestControlRun(_ context.Context, _ int64, kind string, since time.Time) (passed, found bool, err error) {
	f.since = since
	r := f.results[kind]
	return r.passed, r.found, nil
}

func newTestCodeJudgeTask(t *testing.T) *tasksdomain.Task {
	t.Helper()
	langID := 71
	task, err := tasksdomain.NewTask(tasksdomain.TypeCodeJudge, nil, tasksdomain.Draft{
		Slug: "two-sum", Title: "Two Sum", Difficulty: tasksdomain.DifficultyEasy, LanguageID: &langID,
	})
	if err != nil {
		t.Fatalf("NewTask() вернул ошибку: %v", err)
	}
	return task
}

// allGreen — исход трёх контрольных прогонов, при котором Verify()
// проходит: эталонное решение пройдено, пустая и обходная попытки провалены.
func allGreen() map[string]controlRunResult {
	return map[string]controlRunResult{
		"reference": {passed: true, found: true},
		"empty":     {passed: false, found: true},
		"bypass":    {passed: false, found: true},
	}
}

func TestVerifyRejectsWhenReferenceMissing(t *testing.T) {
	results := allGreen()
	delete(results, "reference")
	s := &Service{repo: &fakeTaskRepo{task: newTestCodeJudgeTask(t)}, controlRuns: &fakeControlRuns{results: results}}
	if _, err := s.Verify(context.Background(), 1); err == nil {
		t.Error("Verify() без эталонного прогона должен вернуть ошибку")
	}
}

func TestVerifyRejectsWhenReferenceFails(t *testing.T) {
	results := allGreen()
	results["reference"] = controlRunResult{passed: false, found: true}
	s := &Service{repo: &fakeTaskRepo{task: newTestCodeJudgeTask(t)}, controlRuns: &fakeControlRuns{results: results}}
	if _, err := s.Verify(context.Background(), 1); err == nil {
		t.Error("Verify() с проваленным эталонным решением должен вернуть ошибку")
	}
}

func TestVerifyRejectsWhenEmptyPasses(t *testing.T) {
	results := allGreen()
	results["empty"] = controlRunResult{passed: true, found: true}
	s := &Service{repo: &fakeTaskRepo{task: newTestCodeJudgeTask(t)}, controlRuns: &fakeControlRuns{results: results}}
	if _, err := s.Verify(context.Background(), 1); err == nil {
		t.Error("Verify() должен отклонить, если пустая попытка почему-то прошла — чекер ничего не проверяет")
	}
}

func TestVerifyRejectsWhenBypassPasses(t *testing.T) {
	results := allGreen()
	results["bypass"] = controlRunResult{passed: true, found: true}
	s := &Service{repo: &fakeTaskRepo{task: newTestCodeJudgeTask(t)}, controlRuns: &fakeControlRuns{results: results}}
	if _, err := s.Verify(context.Background(), 1); err == nil {
		t.Error("Verify() должен отклонить, если обходное решение почему-то прошло — чекер обходится")
	}
}

func TestVerifyRejectsWhenBypassMissing(t *testing.T) {
	results := allGreen()
	delete(results, "bypass")
	s := &Service{repo: &fakeTaskRepo{task: newTestCodeJudgeTask(t)}, controlRuns: &fakeControlRuns{results: results}}
	if _, err := s.Verify(context.Background(), 1); err == nil {
		t.Error("Verify() без обходного прогона должен вернуть ошибку")
	}
}

// Счётчик конструктора и Verify читают одно и то же: два сошедшихся прогона
// дают 2 из 3 и отказ Verify, три — 3 из 3 и успех.
func TestControlRunStatusMatchesVerify(t *testing.T) {
	results := allGreen()
	results["bypass"] = controlRunResult{found: false}
	runs := &fakeControlRuns{results: results}
	task := newTestCodeJudgeTask(t)
	s := &Service{repo: &fakeTaskRepo{task: task}, controlRuns: runs}

	st, err := s.ControlRunStatus(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if st.Matched() != 2 || st.Verified {
		t.Fatalf("ожидали 2 из 3 и непроверенную задачу, получили %d, verified=%v", st.Matched(), st.Verified)
	}
	if !runs.since.Equal(task.UpdatedAt()) {
		t.Errorf("прогоны должны считаться с момента последнего изменения задачи %v, получили %v", task.UpdatedAt(), runs.since)
	}
	if _, err := s.Verify(context.Background(), 1); err == nil {
		t.Error("при 2 из 3 Verify должен отказать")
	}
}
