// Package port — интерфейсы, которые нужны application-слою submissions.
package port

import (
	"context"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/scope"
	"time"

	submissionsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/submissions/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
)

// ErrAlreadyGraded — сабмит уже оценён (или оценивается параллельно):
// Save обновляет его только из manual_review.
var ErrAlreadyGraded = apperr.Conflict("сабмит уже оценён")

type Repository interface {
	Save(ctx context.Context, q db.Querier, s *submissionsdomain.Submission) error
	FindByID(ctx context.Context, id int64) (*submissionsdomain.Submission, error)
	ListByUser(ctx context.Context, userID int64, limit int, cursor int64) ([]*submissionsdomain.Submission, int, error)
	// ListByTask — userID сужает список до попыток одного студента (экран
	// проверки, ссылка "посмотреть попытки" из колонки внимания потока) — nil
	// не фильтрует, тот же маршрут и тот же список, что и очередь проверки.
	// status сужает до конкретного статуса (очередь проверки — только
	// manual_review) — тоже nil не фильтрует.
	ListByTask(ctx context.Context, taskID int64, userID *int64, only scope.Filter, status *submissionsdomain.Status, limit int, cursor int64) ([]*submissionsdomain.Submission, int, error)
	ListPassedByUserAndTask(ctx context.Context, userID, taskID int64) ([]*submissionsdomain.Submission, error)
	// FindLatestByUserAndTask — последний сабмит пользователя по задаче,
	// независимо от статуса (см. экран урока: чтобы показать панель тестов
	// или состояние "ждёт ручной проверки", нужен именно последний, не
	// только успешный — тот отдаёт ListPassedByUserAndTask). nil, если
	// сабмитов ещё не было.
	FindLatestByUserAndTask(ctx context.Context, userID, taskID int64) (*submissionsdomain.Submission, error)
	// FindRecentManualReview — в транзакции q берёт блокировку по
	// (пользователь, задача) и ищет его сабмит, ждущий ручной проверки,
	// созданный после since: повторная отправка на проверку (двойной клик)
	// в этом окне — та же отправка, а не вторая строка в очереди учителя.
	FindRecentManualReview(ctx context.Context, q db.Querier, userID, taskID int64, since time.Time) (*submissionsdomain.Submission, error)
	ListAllDistinctPassedTaskIDs(ctx context.Context, userID int64) ([]int64, error)
	// ListPassedAmong — какие из taskIDs пользователь прошёл (разные, не
	// пробные): в отличие от ListAllDistinctPassedTaskIDs не растёт с
	// историей пользователя, а ограничена размером набора.
	ListPassedAmong(ctx context.Context, userID int64, taskIDs []int64) ([]int64, error)
	// ListPassedTaskIDsByUserAsOf — разные пройденные задачи КАЖДОГО
	// пользователя на момент cutoff (сабмиты строго раньше него): источник
	// лестницы очков "как было" для закрытия сезона и недельных снимков.
	// ListFirstPassedTaskIDsByUserBetween — задачи, впервые пройденные
	// пользователем внутри окна [from, to): очки сезона — только за то, что
	// заработано в окне, задача, решённая раньше, в него не входит.
	ListFirstPassedTaskIDsByUserBetween(ctx context.Context, from, to time.Time) (map[int64][]int64, error)
	ListPassedTaskIDsByUserAsOf(ctx context.Context, cutoff time.Time) (map[int64][]int64, error)
	// ListFirstPassesBetween — те же задачи, что у
	// ListFirstPassedTaskIDsByUserBetween, но поштучно, с моментом первого
	// прохождения (история лестницы сезона по дням).
	ListFirstPassesBetween(ctx context.Context, from, to time.Time) ([]FirstPass, error)
	// ListDistinctPassedTaskIDsOf — разные задачи, пройденные (зачтённый не
	// пробный сабмит) хоть кем-то из userIDs; nil — всеми. Первый шаг
	// лестницы очков додзё: очки задач приходят из tasks, а не JOIN'ом.
	ListDistinctPassedTaskIDsOf(ctx context.Context, userIDs []int64) ([]int64, error)
	// DojoLadderPage — лестница очков додзё одним запросом: верх из limit
	// строк, число всех участников и строка viewerID с его местом (nil, если
	// он не решил ни одной задачи). Очки — сумма taskPoints по РАЗНЫМ
	// пройденным задачам (задачи нет в карте — 0 очков, но в "решено"
	// считается), порядок — очки по убыванию, при равенстве — id по
	// возрастанию. userIDs сужает лестницу (nil — вся).
	DojoLadderPage(ctx context.Context, userIDs []int64, taskPoints map[int64]int, viewerID int64, limit int) (DojoLadderPage, error)
	CountDistinctPassedTasks(ctx context.Context, userID int64, taskIDs []int64) (int, error)
	// FirstPassedSubmissionIDs — id первого зачтённого не пробного сабмита
	// пользователя по каждой задаче из taskIDs; задачи без зачёта в карте
	// отсутствуют.
	FirstPassedSubmissionIDs(ctx context.Context, userID int64, taskIDs []int64) (map[int64]int64, error)

	// SaveTestResults — результаты по тестам/проверкам чекера конкретного
	// сабмита, в той же транзакции, что и сам сабмит (см. application/command).
	SaveTestResults(ctx context.Context, q db.Querier, submissionID int64, results []submissionsdomain.TestResult) error
	// ListTestResults — для отдачи наружу вместе с сабмитом (DTO).
	ListTestResults(ctx context.Context, submissionID int64) ([]submissionsdomain.TestResult, error)
	// ListTestResultsBySubmissionIDs — то же самое, батчем, для списков
	// сабмитов (история, очередь проверки) — без N+1.
	ListTestResultsBySubmissionIDs(ctx context.Context, submissionIDs []int64) (map[int64][]submissionsdomain.TestResult, error)
	// StuckOn — тест/проверка, проваленная во всех сабмитах подряд в
	// пределах последних submissionsdomain.StuckStreak сабмитов задачи ИЛИ
	// 7 дней (что короче), без единого success между ними. Сабмиты без
	// единого результата теста (ошибка компиляции, таймаут окружения) в
	// расчёт не идут — это шум, не застревание на конкретном тесте. nil,
	// если такого теста нет.
	StuckOn(ctx context.Context, userID, taskID int64) (*submissionsdomain.StuckTest, error)
	// ListStuckPairs — то же правило, что у StuckOn, но для всех пар
	// (пользователь из userIDs, задача из taskIDs) одним запросом: какие
	// пары сейчас застряли. Имени теста нет — нужен только сам факт
	// (сводка потоков в обзоре мастерской).
	ListStuckPairs(ctx context.Context, userIDs, taskIDs []int64) ([]StuckPair, error)
	// ListLowSuccessRateTasks — задачи с kyu-тиром, у которых процент сдач
	// ниже ratio × медианы своего тира (медиана — среди задач тира хотя бы
	// с одним решением, тир не меньше minSample таких задач, нулевая
	// медиана не в счёт); по возрастанию id, не больше limit. Второе
	// значение — сколько таких задач всего. Тир читается из core.tasks.
	ListLowSuccessRateTasks(ctx context.Context, minSample int, ratio float64, limit int) ([]LowSuccessTask, int, error)
	// ListPendingReview — страница сабмитов в статусе manual_review по
	// набору задач от набора пользователей, от старых к новым (порядок
	// очереди проверки: id ASC, курсор — id последнего на предыдущей
	// странице, 0 — с начала), и их общее число. Без названия задачи —
	// submissions его не знает, заголовок подставляет вызывающая сторона
	// (см. groups, bridge на submissions).
	ListPendingReview(ctx context.Context, taskIDs, userIDs []int64, limit int, cursor int64) ([]PendingReview, int, error)
	// CountPendingReview — сколько таких сабмитов всего (тот же фильтр).
	CountPendingReview(ctx context.Context, taskIDs, userIDs []int64) (int, error)
	// TaskStatsBatch — витринная агрегация по набору задач (каталог миссий,
	// см. tasks): сколько разных пользователей решили и какой процент
	// сабмитов проходит. Задач без единого сабмита в карте нет.
	TaskStatsBatch(ctx context.Context, taskIDs []int64) (map[int64]TaskStats, error)
	// ProgressCells — журнал потока: по каждой паре (пользователь, задача)
	// из наборов, где есть хоть одна не пробная сдача, — одна ячейка.
	ProgressCells(ctx context.Context, userIDs, taskIDs []int64) ([]ProgressCell, error)
	// PageBySuccessRate — окно [offset, offset+limit) из taskIDs,
	// переупорядоченных по проценту сдач (как TaskStats.SuccessRatePct) по
	// убыванию; задачи без единого сабмита — в конце, при равном проценте —
	// исходный порядок taskIDs. Сортировка и окно — в SQL: наружу уходит
	// только страница id, а не статистика по всему набору.
	PageBySuccessRate(ctx context.Context, taskIDs []int64, offset, limit int) ([]int64, error)
	// PageBySolvers — то же окно, но по числу разных пользователей, решивших
	// задачу (как TaskStats.SolvedCount), по убыванию; при равенстве —
	// исходный порядок taskIDs.
	PageBySolvers(ctx context.Context, taskIDs []int64, offset, limit int) ([]int64, error)
	// ViewerTaskSets — все задачи, по которым у пользователя есть не
	// пробные сабмиты, разложенные на решённые (есть зачтённый) и начатые
	// (сабмиты есть, зачтённого нет), — одним запросом. Оба среза не nil.
	ViewerTaskSets(ctx context.Context, userID int64) (solved, attempted []int64, err error)
	// ViewerStatesBatch — "solved"/"attempted" для задач, по которым у
	// пользователя есть хоть один сабмит; отсутствие ключа значит "new"
	// (ещё не пробовал) — решает вызывающая сторона, не этот метод.
	ViewerStatesBatch(ctx context.Context, userID int64, taskIDs []int64) (map[int64]string, error)
	// LatestDuelProgress — лучший счёт участника среди ВСЕХ его сдач,
	// привязанных к этой дуэли (duel_id), не только последней (см. Волна 2,
	// Блок 1): полоса прогресса соперника не должна регрессировать, если
	// студент сначала прошёл 4 теста из 5, а потом дал заведомо неудачную
	// попытку. found=false — по этой дуэли от этого пользователя сдач вообще
	// не было (0:0 в счёте тестов ещё не значит "не пытался").
	LatestDuelProgress(ctx context.Context, duelID, userID int64) (passed, total int, found bool, err error)
	// LatestControlRun — см. Волна 2, Блок 4, submissionsdomain.ControlRunKind:
	// исход самого свежего контрольного прогона задачи заданного вида.
	// found=false — такого прогона ещё не было.
	LatestControlRun(ctx context.Context, taskID int64, kind submissionsdomain.ControlRunKind, since time.Time) (passed, found bool, err error)
}

// ProgressCell — сдачи одного пользователя по одной задаче (только не
// пробные). AttemptsToPass — сдачи по первый зачёт включительно (0 — зачёта
// нет); FirstPassedAt — nil, пока зачёта нет; InReview — есть сдача,
// ждущая ручной проверки.
type ProgressCell struct {
	UserID         int64
	TaskID         int64
	Attempts       int
	AttemptsToPass int
	FirstAttemptAt time.Time
	LastAttemptAt  time.Time
	FirstPassedAt  *time.Time
	InReview       bool
}

// TaskStats — витринная агрегация по задаче: сколько разных пользователей
// её решили и какой процент сабмитов проходит (среди уже решённых судом
// pass/fail — pending/manual_review не в счёт, они ещё не решены).
type TaskStats struct {
	SolvedCount    int
	SuccessRatePct int
}

// DojoLadderRow — строка лестницы очков додзё с местом (1 — первое).
type DojoLadderRow struct {
	UserID int64
	Place  int
	Points int
	Solved int
}

// DojoLadderPage — страница лестницы очков додзё: Items — верх лестницы,
// Total — сколько всего в ней участников, Me — строка зрителя (nil — его
// в лестнице нет).
type DojoLadderPage struct {
	Items []DojoLadderRow
	Total int
	Me    *DojoLadderRow
}

// StuckPair — пользователь застрял на задаче (см. StuckOn).
type StuckPair struct {
	UserID int64
	TaskID int64
}

// LowSuccessTask — задача, которую сдают резко хуже, чем задачи её kyu-тира.
type LowSuccessTask struct {
	TaskID         int64
	KyuTier        int
	SuccessRatePct int
	MedianPct      int
}

// PendingReview — сабмит, ждущий ручной проверки; лёгкая проекция, не
// доменный тип (используется только для очереди проверки).
type PendingReview struct {
	SubmissionID int64
	TaskID       int64
	UserID       int64
	SubmittedAt  time.Time
}

// CheckMode — режим проверки задачи ssh_sandbox. Значения совпадают с
// tasks, но это собственный тип модуля.
type CheckMode string

const (
	CheckModeAuto   CheckMode = "auto"
	CheckModeManual CheckMode = "manual"
)

// Task — то, что submissions знает о задаче для проверки решения. Собственный
// тип модуля, чужой доменный тип сюда не протекает (см. platform/composition/bridge).
type Task struct {
	ID               int64
	CourseID         *int64
	LanguageID       *int
	CPUTimeLimit     *float64
	CheckMode        *CheckMode
	CheckerScript    *string
	DiagnosticScript *string
}

// TestCase — тест-кейс задачи code_judge.
type TestCase struct {
	ID             int64
	Name           string
	Input          string
	ExpectedOutput string
	Hidden         bool
}

// TaskReader — узкий порт на задачи: сама задача, её тест-кейсы, id всех
// задач курса (для пересчёта прогресса) и сумма очков додзё по набору задач
// (сложность и очки — знание модуля tasks, сюда приходит только итог).
type TaskReader interface {
	Get(ctx context.Context, id int64) (*Task, error)
	ListTestCases(ctx context.Context, taskID int64) ([]*TestCase, error)
	ListTaskIDsByCourse(ctx context.Context, courseID int64) ([]int64, error)
	TotalPoints(ctx context.Context, taskIDs []int64) (int, error)
	// PointsByTask — очки додзё каждой задачи набора по отдельности.
	PointsByTask(ctx context.Context, taskIDs []int64) (map[int64]int, error)
}

// FirstPass — первое успешное (не пробное) прохождение задачи пользователем.
type FirstPass struct {
	UserID int64
	TaskID int64
	At     time.Time
}

// EnrollmentProgressRecomputer — узкий write-порт: зачёт сабмита
// пересчитывает прогресс энролла курса — целится в enrollment/application/
// command, а не query, потому что мутирует.
type EnrollmentProgressRecomputer interface {
	RecomputeProgress(ctx context.Context, userID, courseID int64, passedTasks, totalTasks int) error
}

// SandboxSessionReader и SandboxSessionEnder — TriggerCheck/SubmitManual
// работают с живой песочницей студента, но не зависят от
// sandboxsessions.Service целиком. Раньше это был один смешанный интерфейс
// (SandboxSessionAccessor) — под CQRS раздельные направления (чтение vs
// уничтожение сессии) целятся в разные объекты соседа (query vs command).
type SandboxSessionReader interface {
	ActiveSandboxID(ctx context.Context, userID, taskID int64) (string, error)
}

type SandboxSessionEnder interface {
	End(ctx context.Context, userID, taskID int64) error
}

// ActiveDuelFinder — есть ли у пользователя активная дуэль по этой задаче
// прямо сейчас (см. Волна 2, Блок 1) — мост на duels.Query
// (internal/platform/composition/bridge), duelsquery.Service структурно
// подходит: у него уже есть метод FindActiveDuelID с этой же сигнатурой.
// nil — активной дуэли нет, сабмит обычный, ни к чему не привязан.
type ActiveDuelFinder interface {
	FindActiveDuelID(ctx context.Context, userID, taskID int64) (*int64, error)
}
