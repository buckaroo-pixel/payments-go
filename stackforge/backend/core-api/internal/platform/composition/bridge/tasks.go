package bridge

import (
	"context"
	"fmt"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/hiddentasks"
	"time"

	commentsport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/comments/application/port"
	duelsport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/duels/application/port"
	notificationsport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/notifications/application/port"
	sandboxsessionsport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/sandboxsessions/application/port"
	submissionsport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/submissions/application/port"
	submissionsquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/submissions/application/query"
	submissionsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/submissions/domain"
	tasksquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/tasks/application/query"
	tasksdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/tasks/domain"
)

// TaskReader адаптирует tasks.query к порту TaskReader потребителя: T —
// локальный тип задачи потребителя.
type TaskReader[T any] struct {
	q    *tasksquery.Service
	conv func(*tasksdomain.Task) T
}

// Tasks строит мост задач для потребителя с локальным типом T.
func Tasks[T any](q *tasksquery.Service, conv func(*tasksdomain.Task) T) *TaskReader[T] {
	return &TaskReader[T]{q: q, conv: conv}
}

func (r *TaskReader[T]) Get(ctx context.Context, id int64) (*T, error) {
	t, err := r.q.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	v := r.conv(t)
	return &v, nil
}

func CommentsTask(t *tasksdomain.Task) commentsport.Task { return commentsport.Task{ID: t.ID()} }

// DuelsTask — AutoCheckable: code_judge всегда, ssh_sandbox только при
// check_mode=auto (см. duelsport, package doc у Task).
func DuelsTask(t *tasksdomain.Task) duelsport.Task {
	auto := t.Type() == tasksdomain.TypeCodeJudge ||
		(t.CheckMode() != nil && *t.CheckMode() == tasksdomain.CheckModeAuto)
	return duelsport.Task{ID: t.ID(), AutoCheckable: auto}
}

// DuelsTaskTitles — мост tasks.query к duelshttp.TaskTitleReader: названия
// задач страницы «мои дуэли» одним запросом (GetMany).
type DuelsTaskTitles struct{ q *tasksquery.Service }

func NewDuelsTaskTitles(q *tasksquery.Service) *DuelsTaskTitles { return &DuelsTaskTitles{q: q} }

func (b *DuelsTaskTitles) Titles(ctx context.Context, ids []int64) (map[int64]string, error) {
	list, err := b.q.GetMany(ctx, ids)
	if err != nil {
		return nil, err
	}
	titles := make(map[int64]string, len(list))
	for _, t := range list {
		titles[t.ID()] = t.Title()
	}
	return titles, nil
}

func NotificationsTask(t *tasksdomain.Task) notificationsport.Task {
	return notificationsport.Task{Title: t.Title()}
}

func SandboxSessionsTask(t *tasksdomain.Task) sandboxsessionsport.Task {
	return sandboxsessionsport.Task{HasCheckMode: t.CheckMode() != nil, SandboxTTLMinutes: t.SandboxTTLMinutes()}
}

// SubmissionsTasks — мост tasks.query к submissionsport.TaskReader (у
// submissions широкий порт: задача, тест-кейсы, id задач курса, очки).
type SubmissionsTasks struct {
	q      *tasksquery.Service
	hidden hiddentasks.Finder
}

func NewSubmissionsTasks(q *tasksquery.Service, hidden hiddentasks.Finder) *SubmissionsTasks {
	return &SubmissionsTasks{q: q, hidden: hidden}
}

func (r *SubmissionsTasks) Get(ctx context.Context, id int64) (*submissionsport.Task, error) {
	t, err := r.q.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	out := &submissionsport.Task{
		ID: t.ID(), CourseID: t.CourseID(), LanguageID: t.LanguageID(), CPUTimeLimit: t.CPUTimeLimit(),
		CheckerScript: t.CheckerScript(), DiagnosticScript: t.DiagnosticScript(),
	}
	if m := t.CheckMode(); m != nil {
		cm := submissionsport.CheckMode(*m)
		out.CheckMode = &cm
	}
	return out, nil
}

func (r *SubmissionsTasks) ListTestCases(ctx context.Context, taskID int64) ([]*submissionsport.TestCase, error) {
	list, err := r.q.ListTestCases(ctx, taskID)
	if err != nil {
		return nil, err
	}
	out := make([]*submissionsport.TestCase, len(list))
	for i, c := range list {
		name := c.Name()
		if name == "" {
			name = fmt.Sprintf("тест %d", i+1)
		}
		out[i] = &submissionsport.TestCase{ID: c.ID(), Name: name, Input: c.Input(), ExpectedOutput: c.ExpectedOutput(), Hidden: c.Hidden()}
	}
	return out, nil
}

// ListTaskIDsByCourse — задачи курса, которые считаются в его прогрессе: без
// задач уроков-черновиков (их студенту не видно, и ждать их решения нельзя).
func (r *SubmissionsTasks) ListTaskIDsByCourse(ctx context.Context, courseID int64) ([]int64, error) {
	list, err := r.q.ListByCourse(ctx, courseID)
	if err != nil {
		return nil, err
	}
	hidden, err := r.hidden.ForCourse(ctx, courseID)
	if err != nil {
		return nil, err
	}
	ids := make([]int64, 0, len(list))
	for _, t := range list {
		if !hidden[t.ID()] {
			ids = append(ids, t.ID())
		}
	}
	return ids, nil
}

func (r *SubmissionsTasks) TotalPoints(ctx context.Context, taskIDs []int64) (int, error) {
	byTask, err := r.q.PointsByIDs(ctx, taskIDs)
	if err != nil {
		return 0, err
	}
	points := 0
	for _, p := range byTask {
		points += p
	}
	return points, nil
}

func (r *SubmissionsTasks) PointsByTask(ctx context.Context, taskIDs []int64) (map[int64]int, error) {
	return r.q.PointsByIDs(ctx, taskIDs)
}

// TasksControlRuns — мост submissions.query к tasksport.ControlRunReader
// (см. Волна 2, Блок 4) — обратное направление относительно SubmissionsTasks
// выше: tasks спрашивает submissions про исходы контрольных прогонов при
// Verify. kind приходит строкой (tasksport не знает submissionsdomain.ControlRunKind,
// см. CLAUDE.md, правило зависимостей) — конвертируется здесь же.
type TasksControlRuns struct {
	q *submissionsquery.Service
}

func NewTasksControlRuns(q *submissionsquery.Service) *TasksControlRuns {
	return &TasksControlRuns{q: q}
}

func (r *TasksControlRuns) LatestControlRun(ctx context.Context, taskID int64, kind string, since time.Time) (passed, found bool, err error) {
	return r.q.LatestControlRun(ctx, taskID, submissionsdomain.ControlRunKind(kind), since)
}
