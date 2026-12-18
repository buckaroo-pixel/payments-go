// Package query — операции tasks, которые только читают.
package query

import (
	"context"

	tasksport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/tasks/application/port"
	tasksdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/tasks/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
)

type Service struct {
	repo    tasksport.Repository
	courses tasksport.CourseReader
}

func NewService(repo tasksport.Repository, coursesReader tasksport.CourseReader) *Service {
	return &Service{repo: repo, courses: coursesReader}
}

func (s *Service) ListByCourse(ctx context.Context, courseID int64) ([]*tasksdomain.Task, error) {
	if _, err := s.courses.Get(ctx, courseID); err != nil {
		return nil, err
	}
	return s.repo.ListTasksByCourse(ctx, courseID)
}

func (s *Service) Get(ctx context.Context, id int64) (*tasksdomain.Task, error) {
	t, err := s.repo.FindTaskByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if t == nil {
		return nil, apperr.NotFound("задача не найдена")
	}
	return t, nil
}

// GetMany — батч вместо N вызовов Get подряд. В отличие от Get, тихо
// пропускает id несуществующих задач (например, задачу удалили после того,
// как по ней уже был зачтён сабмит) — это не повод падать тому, кто считает
// очки додзё по истории пользователя.
func (s *Service) GetMany(ctx context.Context, ids []int64) ([]*tasksdomain.Task, error) {
	return s.repo.ListTasksByIDs(ctx, ids)
}

// PointsByIDs — очки додзё каждой задачи набора (по её сложности, см.
// tasksdomain.Difficulty.Points). Как и GetMany, тихо пропускает id
// несуществующих задач.
func (s *Service) PointsByIDs(ctx context.Context, ids []int64) (map[int64]int, error) {
	diffs, err := s.repo.ListDifficultiesByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make(map[int64]int, len(diffs))
	for id, d := range diffs {
		out[id] = d.Points()
	}
	return out, nil
}

// Catalog — страница каталога "Миссий" (задачи вне курсов) и сколько всего
// миссий проходит фильтр (см. tasksport.CatalogQuery).
func (s *Service) Catalog(ctx context.Context, q tasksport.CatalogQuery) ([]*tasksdomain.Task, tasksport.CatalogCounts, error) {
	return s.repo.ListCatalog(ctx, q)
}

// CatalogIDs — id всех миссий под фильтром в порядке «по уровню» — для
// порядков, ключ которых живёт вне tasks (процент сдач).
func (s *Service) CatalogIDs(ctx context.Context, f tasksport.CatalogFilter, levels []tasksport.TierRank) ([]int64, error) {
	return s.repo.CatalogIDs(ctx, f, levels)
}

// CatalogTags — теги видимых миссий с числом задач, частые первыми (чипы
// фильтра каталога); branch — только эта ветка, "" — обе.
func (s *Service) CatalogTags(ctx context.Context, verifiedOnly bool, branch tasksdomain.Type) ([]tasksport.TagCount, error) {
	return s.repo.CatalogTags(ctx, verifiedOnly, branch)
}

// ListAll — курсовые задачи и миссии разом (см. процент прогресса по ветке).
func (s *Service) ListAll(ctx context.Context) ([]*tasksdomain.Task, error) {
	return s.repo.ListAll(ctx)
}

// CountAll — сколько задач в каталоге (обзор мастерской).
func (s *Service) CountAll(ctx context.Context) (int, error) {
	return s.repo.CountAll(ctx)
}

// ListUnverified — см. tasksport.Repository.ListUnverified.
func (s *Service) ListUnverified(ctx context.Context, limit int) ([]tasksport.UnverifiedTask, int, error) {
	return s.repo.ListUnverified(ctx, limit)
}

// CountTiers — см. tasksport.Repository.CountTiers.
func (s *Service) CountTiers(ctx context.Context, solvedIDs []int64) ([]tasksport.TierCount, error) {
	return s.repo.CountTiers(ctx, solvedIDs)
}

// CountByCourses — число задач каждого курса (экран «Курсы»).
func (s *Service) CountByCourses(ctx context.Context, courseIDs []int64) (map[int64]int, error) {
	return s.repo.CountByCourses(ctx, courseIDs)
}

// CountManualByCourse — сколько задач курса проверяются вручную (проверка перед
// публикацией платформенного курса, где преподавателя нет).
func (s *Service) CountManualByCourse(ctx context.Context, courseID int64) (int, error) {
	return s.repo.CountManualByCourse(ctx, courseID)
}

// ListIDsByCourses — id задач каждого курса одним запросом. В отличие от
// ListByCourse, существование курса не проверяет: вызывающая сторона уже
// держит id из своих строк.
func (s *Service) ListIDsByCourses(ctx context.Context, courseIDs []int64) (map[int64][]int64, error) {
	return s.repo.ListIDsByCourses(ctx, courseIDs)
}

// ListByLesson — практика конкретного урока (см. пакет lessons).
func (s *Service) ListByLesson(ctx context.Context, lessonID int64) ([]*tasksdomain.Task, error) {
	return s.repo.ListTasksByLesson(ctx, lessonID)
}

// IDsGroupedByLesson — id задач курса по урокам (см. оглавление курса,
// httpserver.handleListLessonsByCourse).
func (s *Service) IDsGroupedByLesson(ctx context.Context, courseID int64) (map[int64][]int64, error) {
	return s.repo.ListTaskIDsGroupedByLesson(ctx, courseID)
}

// LessonTaskIDsByCourses — id задач по урокам для набора курсов одним
// запросом (см. IDsGroupedByLesson).
func (s *Service) LessonTaskIDsByCourses(ctx context.Context, courseIDs []int64) (map[int64]map[int64][]int64, error) {
	return s.repo.ListLessonTaskIDsByCourses(ctx, courseIDs)
}

// IDsByLessons — id задач указанных уроков (см. platform/hiddentasks).
func (s *Service) IDsByLessons(ctx context.Context, lessonIDs []int64) ([]int64, error) {
	return s.repo.ListIDsByLessons(ctx, lessonIDs)
}

func (s *Service) ListTestCases(ctx context.Context, taskID int64) ([]*tasksdomain.TestCase, error) {
	if _, err := s.Get(ctx, taskID); err != nil {
		return nil, err
	}
	return s.repo.ListTestCasesByTask(ctx, taskID)
}

func (s *Service) Tags(ctx context.Context, taskID int64) ([]string, error) {
	return s.repo.ListTagsByTask(ctx, taskID)
}

// TagsBatch — для списков задач (каталог), без N+1.
func (s *Service) TagsBatch(ctx context.Context, taskIDs []int64) (map[int64][]string, error) {
	return s.repo.ListTagsByTasks(ctx, taskIDs)
}

// TestCaseCountsBatch — см. package doc в application/port.
func (s *Service) TestCaseCountsBatch(ctx context.Context, taskIDs []int64) (map[int64]int, error) {
	return s.repo.TestCaseCountsBatch(ctx, taskIDs)
}

// Search — задачи по названию/описанию; verifiedOnly и excludeCourseIDs
// задают видимость (см. Repository.Search).
func (s *Service) Search(ctx context.Context, q string, verifiedOnly bool, excludeCourseIDs []int64, limit int) ([]*tasksdomain.Task, error) {
	return s.repo.Search(ctx, q, verifiedOnly, excludeCourseIDs, limit)
}

// Reactions — число «нравится» и собственная оценка задачи.
func (s *Service) Reactions(ctx context.Context, taskID, userID int64) (tasksdomain.ReactionSummary, error) {
	return s.repo.ReactionSummary(ctx, taskID, userID)
}

// Similar — до tasksdomain.SimilarLimit похожих задач, в порядке сервера
// (см. Repository.Similar); verifiedOnly и excludeCourseIDs задают видимость
// так же, как у Search.
func (s *Service) Similar(ctx context.Context, taskID int64, verifiedOnly bool, excludeCourseIDs []int64) ([]*tasksdomain.Task, error) {
	if _, err := s.Get(ctx, taskID); err != nil {
		return nil, err
	}
	return s.repo.Similar(ctx, taskID, verifiedOnly, excludeCourseIDs, tasksdomain.SimilarTierWindow, tasksdomain.SimilarLimit)
}
