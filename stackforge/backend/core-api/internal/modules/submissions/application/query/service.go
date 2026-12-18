// Package query — операции submissions, которые только читают.
package query

import (
	"context"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/scope"
	"time"

	submissionsport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/submissions/application/port"
	submissionsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/submissions/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
)

type Service struct {
	repo  submissionsport.Repository
	tasks submissionsport.TaskReader
}

func NewService(repo submissionsport.Repository, tasksReader submissionsport.TaskReader) *Service {
	return &Service{repo: repo, tasks: tasksReader}
}

func (s *Service) Get(ctx context.Context, id int64) (*submissionsdomain.Submission, error) {
	sub, err := s.repo.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if sub == nil {
		return nil, apperr.NotFound("сабмит не найден")
	}
	return sub, nil
}

func (s *Service) ListMine(ctx context.Context, userID int64, limit int, cursor int64) ([]*submissionsdomain.Submission, int, error) {
	return s.repo.ListByUser(ctx, userID, limit, cursor)
}

// ListByTask — сабмиты задачи; only сужает до студентов преподавателя (см.
// platform/scope), admin и прочие вызовы передают пустой фильтр.
func (s *Service) ListByTask(ctx context.Context, taskID int64, userID *int64, only scope.Filter, status *submissionsdomain.Status, limit int, cursor int64) ([]*submissionsdomain.Submission, int, error) {
	if _, err := s.tasks.Get(ctx, taskID); err != nil {
		return nil, 0, err
	}
	return s.repo.ListByTask(ctx, taskID, userID, only, status, limit, cursor)
}

// Languages — языки, на которых принимается решение задачи (см.
// submissionsdomain.LanguagesFor); у задачи без кода — пустой список.
func (s *Service) Languages(ctx context.Context, taskID int64) ([]submissionsdomain.Language, error) {
	t, err := s.tasks.Get(ctx, taskID)
	if err != nil {
		return nil, err
	}
	if t.LanguageID == nil {
		return []submissionsdomain.Language{}, nil
	}
	return submissionsdomain.LanguagesFor(*t.LanguageID), nil
}

// HasSolved — есть ли у пользователя зачтённая (не пробная) сдача задачи:
// гейт «код чужих решений видят только решившие» (см. comments).
func (s *Service) HasSolved(ctx context.Context, userID, taskID int64) (bool, error) {
	states, err := s.repo.ViewerStatesBatch(ctx, userID, []int64{taskID})
	if err != nil {
		return false, err
	}
	return states[taskID] == "solved", nil
}

// ListMyPassedForTask — какими своими сабмитами по задаче пользователь
// может подкрепить комментарий (см. comments, Create).
func (s *Service) ListMyPassedForTask(ctx context.Context, userID, taskID int64) ([]*submissionsdomain.Submission, error) {
	return s.repo.ListPassedByUserAndTask(ctx, userID, taskID)
}

// LatestForTask — последний сабмит пользователя по задаче, независимо от
// статуса (см. экран урока — панель тестов или "ждёт ручной проверки").
func (s *Service) LatestForTask(ctx context.Context, userID, taskID int64) (*submissionsdomain.Submission, error) {
	return s.repo.FindLatestByUserAndTask(ctx, userID, taskID)
}

// TestResults — результаты по тестам конкретного сабмита, для отдачи вместе
// с DTO (HTTP-слой сам решает, сколько деталей показать — скрытые тесты
// студенту урезаются так же, как их условия).
func (s *Service) TestResults(ctx context.Context, submissionID int64) ([]submissionsdomain.TestResult, error) {
	return s.repo.ListTestResults(ctx, submissionID)
}

// TestResultsBatch — то же самое, батчем, для списков сабмитов (история,
// очередь проверки).
func (s *Service) TestResultsBatch(ctx context.Context, submissionIDs []int64) (map[int64][]submissionsdomain.TestResult, error) {
	return s.repo.ListTestResultsBySubmissionIDs(ctx, submissionIDs)
}

// StuckOn — тест/проверка, которую пользователь валит подряд в последних
// сабмитах задачи (см. submissionsdomain.StuckStreak) — источник колонки
// "внимание" в ростере группы.
func (s *Service) StuckOn(ctx context.Context, userID, taskID int64) (*submissionsdomain.StuckTest, error) {
	return s.repo.StuckOn(ctx, userID, taskID)
}

// StuckPairs — какие пары (пользователь, задача) из наборов сейчас
// застряли, одним запросом (см. StuckOn — правило то же).
func (s *Service) StuckPairs(ctx context.Context, userIDs, taskIDs []int64) ([]submissionsport.StuckPair, error) {
	return s.repo.ListStuckPairs(ctx, userIDs, taskIDs)
}

// LowSuccessRateTasks — см. submissionsport.Repository.ListLowSuccessRateTasks.
func (s *Service) LowSuccessRateTasks(ctx context.Context, minSample int, ratio float64, limit int) ([]submissionsport.LowSuccessTask, int, error) {
	return s.repo.ListLowSuccessRateTasks(ctx, minSample, ratio, limit)
}

// SolvedTaskIDs — id всех РАЗНЫХ задач, которые пользователь когда-либо
// прошёл (см. процент прогресса по ветке).
func (s *Service) SolvedTaskIDs(ctx context.Context, userID int64) ([]int64, error) {
	return s.repo.ListAllDistinctPassedTaskIDs(ctx, userID)
}

// SolvedAmong — какие задачи из набора пользователь прошёл; стоимость
// зависит от размера набора, а не от всей истории пользователя (оглавление
// и витрина курсов).
func (s *Service) SolvedAmong(ctx context.Context, userID int64, taskIDs []int64) ([]int64, error) {
	return s.repo.ListPassedAmong(ctx, userID, taskIDs)
}

// FirstPassedSubmissionIDs — id первого зачтённого (не пробного) сабмита
// пользователя по каждой задаче из набора; задач без зачёта в карте нет
// (см. activity: первое ли это прохождение, закрыло ли оно урок).
func (s *Service) FirstPassedSubmissionIDs(ctx context.Context, userID int64, taskIDs []int64) (map[int64]int64, error) {
	return s.repo.FirstPassedSubmissionIDs(ctx, userID, taskIDs)
}

// DojoLeaderboard — лестница очков додзё для лидерборда: верх из limit
// строк, число участников и строка зрителя с местом. Очки — по той же
// формуле, что у DojoPointsAndSolved (сумма очков РАЗНЫХ пройденных задач),
// но для всех разом: очки задач — один вызов tasks, сама лестница, места и
// срез — один SQL-запрос. userIDs сужает лестницу ("моя группа"), nil — вся.
func (s *Service) DojoLeaderboard(ctx context.Context, userIDs []int64, viewerID int64, limit int) (submissionsport.DojoLadderPage, error) {
	taskIDs, err := s.repo.ListDistinctPassedTaskIDsOf(ctx, userIDs)
	if err != nil {
		return submissionsport.DojoLadderPage{}, err
	}
	points := map[int64]int{}
	if len(taskIDs) > 0 {
		if points, err = s.tasks.PointsByTask(ctx, taskIDs); err != nil {
			return submissionsport.DojoLadderPage{}, err
		}
	}
	return s.repo.DojoLadderPage(ctx, userIDs, points, viewerID, limit)
}

// SolvedCount — сколько РАЗНЫХ задач из набора пользователь уже прошёл
// (источник "сдано N" в ростере группы, см. groups).
func (s *Service) SolvedCount(ctx context.Context, userID int64, taskIDs []int64) (int, error) {
	return s.repo.CountDistinctPassedTasks(ctx, userID, taskIDs)
}

// ListPendingReview — страница сабмитов в статусе manual_review по набору
// задач от набора пользователей и их общее число (источник очереди ручной
// проверки потока, см. groups).
func (s *Service) ListPendingReview(ctx context.Context, taskIDs, userIDs []int64, limit int, cursor int64) ([]submissionsport.PendingReview, int, error) {
	return s.repo.ListPendingReview(ctx, taskIDs, userIDs, limit, cursor)
}

// CountPendingReview — размер той же очереди (счётчик «на проверке»).
func (s *Service) CountPendingReview(ctx context.Context, taskIDs, userIDs []int64) (int, error) {
	return s.repo.CountPendingReview(ctx, taskIDs, userIDs)
}

// ProgressCells — ячейки журнала потока (см. порт).
func (s *Service) ProgressCells(ctx context.Context, userIDs, taskIDs []int64) ([]submissionsport.ProgressCell, error) {
	return s.repo.ProgressCells(ctx, userIDs, taskIDs)
}

// TaskStatsBatch — витринная агрегация по задачам (каталог миссий, см. tasks).
func (s *Service) TaskStatsBatch(ctx context.Context, taskIDs []int64) (map[int64]submissionsport.TaskStats, error) {
	return s.repo.TaskStatsBatch(ctx, taskIDs)
}

// PageBySuccessRate — страница каталога миссий «по проценту сдач» (см.
// порт).
func (s *Service) PageBySuccessRate(ctx context.Context, taskIDs []int64, offset, limit int) ([]int64, error) {
	return s.repo.PageBySuccessRate(ctx, taskIDs, offset, limit)
}

// PageBySolvers — страница каталога миссий «популярные» (см. порт).
func (s *Service) PageBySolvers(ctx context.Context, taskIDs []int64, offset, limit int) ([]int64, error) {
	return s.repo.PageBySolvers(ctx, taskIDs, offset, limit)
}

// ViewerTaskSets — решённые и начатые пользователем задачи (фильтр
// каталога по состоянию зрителя, см. порт).
func (s *Service) ViewerTaskSets(ctx context.Context, userID int64) (solved, attempted []int64, err error) {
	return s.repo.ViewerTaskSets(ctx, userID)
}

// ViewerStatesBatch — "solved"/"attempted" по задачам для конкретного
// пользователя (каталог миссий, см. tasks); отсутствие ключа — "new".
func (s *Service) ViewerStatesBatch(ctx context.Context, userID int64, taskIDs []int64) (map[int64]string, error) {
	return s.repo.ViewerStatesBatch(ctx, userID, taskIDs)
}

// DojoPoints — сумма очков додзё по всем РАЗНЫМ пройденным задачам
// пользователя (по сложности каждой, см. tasks.Difficulty.Points), глобально
// по всем курсам и вне курсов. Единственный публичный вход для домена rank —
// тот не знает ни про submissions, ни про tasks напрямую.
func (s *Service) DojoPoints(ctx context.Context, userID int64) (int, error) {
	points, _, err := s.DojoPointsAndSolved(ctx, userID)
	return points, err
}

// LatestDuelProgress — см. package doc в application/port (duelsport.ProgressReader
// удовлетворяется структурно этим методом, без моста).
func (s *Service) LatestDuelProgress(ctx context.Context, duelID, userID int64) (passed, total int, found bool, err error) {
	return s.repo.LatestDuelProgress(ctx, duelID, userID)
}

// LatestControlRun — см. package doc в application/port (мост
// bridge.TasksControlRuns, tasksport.ControlRunReader).
func (s *Service) LatestControlRun(ctx context.Context, taskID int64, kind submissionsdomain.ControlRunKind, since time.Time) (passed, found bool, err error) {
	return s.repo.LatestControlRun(ctx, taskID, kind, since)
}

// DojoPointsAndSolved — то же самое, что DojoPoints, плюс число решённых
// задач тем же проходом (источник колонки "задач" лестницы очков додзё в
// лидерборде, см. platform/httpserver) — не гонять ListAllDistinctPassedTaskIDs
// дважды ради одного числа, которое уже посчитано.
func (s *Service) DojoPointsAndSolved(ctx context.Context, userID int64) (points int, solved int, err error) {
	taskIDs, err := s.repo.ListAllDistinctPassedTaskIDs(ctx, userID)
	if err != nil {
		return 0, 0, err
	}
	if len(taskIDs) == 0 {
		return 0, 0, nil
	}
	points, err = s.tasks.TotalPoints(ctx, taskIDs)
	return points, len(taskIDs), err
}

// LadderEntry — очки и число решённых задач одного пользователя на момент.
type LadderEntry struct {
	UserID int64
	Points int
	Solved int
}

// LadderAsOf — лестница очков додзё "как было" на cutoff, без сортировки
// (порядок и места — забота потребителя, см. seasons). Очки считаются тем
// же tasks.TotalPoints, что и DojoPointsAndSolved.
func (s *Service) LadderAsOf(ctx context.Context, cutoff time.Time) ([]LadderEntry, error) {
	byUser, err := s.repo.ListPassedTaskIDsByUserAsOf(ctx, cutoff)
	if err != nil {
		return nil, err
	}
	return s.ladderFrom(ctx, byUser)
}

// LadderBetween — очки, ЗАРАБОТАННЫЕ в окне [from, to): считаются только
// задачи, впервые пройденные внутри него (лестница сезона).
func (s *Service) LadderBetween(ctx context.Context, from, to time.Time) ([]LadderEntry, error) {
	byUser, err := s.repo.ListFirstPassedTaskIDsByUserBetween(ctx, from, to)
	if err != nil {
		return nil, err
	}
	return s.ladderFrom(ctx, byUser)
}

// PointEvent — задача, впервые пройденная в окне, с её очками додзё.
type PointEvent struct {
	UserID int64
	At     time.Time
	Points int
}

// PointEventsBetween — те же задачи, что у LadderBetween, поштучно и по
// времени: из них лестница сезона восстанавливается на любой момент окна.
func (s *Service) PointEventsBetween(ctx context.Context, from, to time.Time) ([]PointEvent, error) {
	passes, err := s.repo.ListFirstPassesBetween(ctx, from, to)
	if err != nil {
		return nil, err
	}
	out := make([]PointEvent, 0, len(passes))
	if len(passes) == 0 {
		return out, nil
	}
	seen := map[int64]bool{}
	taskIDs := make([]int64, 0, len(passes))
	for _, p := range passes {
		if !seen[p.TaskID] {
			seen[p.TaskID] = true
			taskIDs = append(taskIDs, p.TaskID)
		}
	}
	points, err := s.tasks.PointsByTask(ctx, taskIDs)
	if err != nil {
		return nil, err
	}
	for _, p := range passes {
		out = append(out, PointEvent{UserID: p.UserID, At: p.At, Points: points[p.TaskID]})
	}
	return out, nil
}

// ladderFrom — очки каждого по его задачам. Очки задач берутся одним
// вызовом tasks на все задачи лестницы сразу, а не по вызову на участника;
// задачи, которой уже нет, в карте нет — 0 очков, как и у TotalPoints.
func (s *Service) ladderFrom(ctx context.Context, byUser map[int64][]int64) ([]LadderEntry, error) {
	out := make([]LadderEntry, 0, len(byUser))
	if len(byUser) == 0 {
		return out, nil
	}
	seen := map[int64]bool{}
	taskIDs := []int64{}
	for _, ids := range byUser {
		for _, id := range ids {
			if !seen[id] {
				seen[id] = true
				taskIDs = append(taskIDs, id)
			}
		}
	}
	pointsByTask, err := s.tasks.PointsByTask(ctx, taskIDs)
	if err != nil {
		return nil, err
	}
	for userID, ids := range byUser {
		points := 0
		for _, id := range ids {
			points += pointsByTask[id]
		}
		out = append(out, LadderEntry{UserID: userID, Points: points, Solved: len(ids)})
	}
	return out, nil
}
