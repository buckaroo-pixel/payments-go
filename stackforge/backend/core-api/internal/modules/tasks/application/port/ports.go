// Package port — интерфейсы, которые нужны application-слою tasks.
package port

import (
	"context"
	"time"

	tasksdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/tasks/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
)

// Repository — порт хранения агрегатов Task и TestCase (дочерняя сущность
// Task, отдельного порта под неё не заводим — жизненный цикл общий).
type Repository interface {
	SaveTask(ctx context.Context, q db.Querier, t *tasksdomain.Task) error
	// SaveTaskTier — только витринный тир (kyu_tier/dan_tier), без updated_at:
	// тир не содержимое задачи, и его правка не должна обесценивать уже
	// сделанные контрольные прогоны (они считаются с последнего изменения
	// задачи, см. tasksdomain.EvaluateControlRun).
	SaveTaskTier(ctx context.Context, q db.Querier, t *tasksdomain.Task) error
	// MarkVerified — проставляет verified_at, не сдвигая updated_at (иначе
	// только что засчитанные контрольные прогоны тут же "устарели" бы), и
	// только если задача не менялась с expectedUpdatedAt и ещё не проверена:
	// правка тест-кейсов между подсчётом прогонов и записью не даст
	// проверить задачу по старым прогонам. false — условие не выполнено.
	MarkVerified(ctx context.Context, q db.Querier, id int64, at, expectedUpdatedAt time.Time) (bool, error)
	FindTaskByID(ctx context.Context, id int64) (*tasksdomain.Task, error)
	ListTasksByCourse(ctx context.Context, courseID int64) ([]*tasksdomain.Task, error)
	ListTasksByIDs(ctx context.Context, ids []int64) ([]*tasksdomain.Task, error)
	// ListDifficultiesByIDs — только сложность задач набора (очки додзё), без
	// остальных полей: лестница считает очки по всем пройденным задачам
	// сразу, тянуть ради этого условия и чекеры незачем. Несуществующих id в
	// карте нет.
	ListDifficultiesByIDs(ctx context.Context, ids []int64) (map[int64]tasksdomain.Difficulty, error)
	Search(ctx context.Context, q string, verifiedOnly bool, excludeCourseIDs []int64, limit int) ([]*tasksdomain.Task, error)
	// ListCatalog — страница каталога миссий (задачи вне курсов) и сколько
	// всего миссий проходит фильтр; фильтр, порядок и окно — в SQL.
	ListCatalog(ctx context.Context, q CatalogQuery) ([]*tasksdomain.Task, CatalogCounts, error)
	// CatalogIDs — id всех миссий, проходящих фильтр, в порядке
	// CatalogSortLevel: основа для порядков, ключ которых tasks не видит
	// (процент сдач и число решивших — у submissions).
	CatalogIDs(ctx context.Context, f CatalogFilter, levels []TierRank) ([]int64, error)
	// CatalogTags — теги видимых миссий с числом задач, частые первыми;
	// branch — только миссии этой ветки, "" — обеих.
	CatalogTags(ctx context.Context, verifiedOnly bool, branch tasksdomain.Type) ([]TagCount, error)
	// ListAll — курсовые задачи и миссии разом, без фильтра. Составные
	// экраны его больше не зовут (см. агрегаты ниже) — остался эталоном
	// для тестов равносильности агрегатов с прежним расчётом.
	ListAll(ctx context.Context) ([]*tasksdomain.Task, error)

	// CountAll — сколько задач в каталоге всего (обзор мастерской).
	CountAll(ctx context.Context) (int, error)
	// ListUnverified — задачи, требующие проверки и ещё не проверенные, по
	// возрастанию id, не больше limit; второе значение — сколько их всего.
	ListUnverified(ctx context.Context, limit int) ([]UnverifiedTask, int, error)
	// CountTiers — число задач по (тип, тир, решена ли) для процента
	// прогресса по ветке: агрегат вместо выгрузки всего каталога.
	CountTiers(ctx context.Context, solvedIDs []int64) ([]TierCount, error)
	// CountByCourses — число задач каждого курса одним запросом (экран «Курсы»).
	CountByCourses(ctx context.Context, courseIDs []int64) (map[int64]int, error)
	// CountManualByCourse — сколько задач курса проверяются вручную.
	CountManualByCourse(ctx context.Context, courseID int64) (int, error)
	// ListIDsByCourses — id задач каждого курса одним запросом (сводка
	// потоков в обзоре мастерской).
	ListIDsByCourses(ctx context.Context, courseIDs []int64) (map[int64][]int64, error)
	ListTasksByLesson(ctx context.Context, lessonID int64) ([]*tasksdomain.Task, error)
	// ListTaskIDsGroupedByLesson — id задач курса, сгруппированные по уроку
	// (только те, у кого lesson_id задан), одним запросом. Единственный
	// публичный потребитель — оглавление курса (см. httpserver,
	// handleListLessonsByCourse): "сколько задач в уроке всего/решено"
	// нельзя считать по одному уроку за раз — N+1 на каждое открытие курса.
	ListTaskIDsGroupedByLesson(ctx context.Context, courseID int64) (map[int64][]int64, error)
	// ListLessonTaskIDsByCourses — то же, что ListTaskIDsGroupedByLesson, для
	// набора курсов разом: курс -> урок -> id задач (витрина «Курсы»).
	ListLessonTaskIDsByCourses(ctx context.Context, courseIDs []int64) (map[int64]map[int64][]int64, error)
	// ListIDsByLessons — id задач указанных уроков одним запросом.
	ListIDsByLessons(ctx context.Context, lessonIDs []int64) ([]int64, error)
	DeleteTask(ctx context.Context, id int64) (bool, error)

	SaveTestCase(ctx context.Context, c *tasksdomain.TestCase) error
	FindTestCaseByID(ctx context.Context, id int64) (*tasksdomain.TestCase, error)
	ListTestCasesByTask(ctx context.Context, taskID int64) ([]*tasksdomain.TestCase, error)
	DeleteTestCase(ctx context.Context, id int64) (bool, error)
	// TestCaseCountsBatch — число тест-кейсов по набору задач без N+1 (у
	// code_judge задачи без тест-кейсов нечем проверять код, см.
	// submissions.SubmitCode). Обзор мастерской считает это в SQL сам
	// (ListUnverified).
	TestCaseCountsBatch(ctx context.Context, taskIDs []int64) (map[int64]int, error)

	// SetTaskTags — заменяет полный набор тегов задачи (upsert по имени в
	// core.tags, затем core.task_tags целиком переписывается под новый
	// список) — теги не собственный агрегат, у них нет отдельного
	// жизненного цикла вне привязки к задачам.
	SetTaskTags(ctx context.Context, q db.Querier, taskID int64, tags []string) error
	ListTagsByTask(ctx context.Context, taskID int64) ([]string, error)
	// ListTagsByTasks — батч для списков задач (каталог), без N+1.
	ListTagsByTasks(ctx context.Context, taskIDs []int64) (map[int64][]string, error)

	// SetReaction — оценка задачи пользователем (итоговое состояние,
	// ReactionNone снимает оценку); ReactionSummary — число «нравится» и
	// своя оценка (число «не нравится» не считается — его не показывают).
	SetReaction(ctx context.Context, taskID, userID int64, r tasksdomain.Reaction) error
	ReactionSummary(ctx context.Context, taskID, userID int64) (tasksdomain.ReactionSummary, error)
	// Similar — похожие задачи (см. adapters/out/postgres, Similar): та же
	// ветка, общий тег или тир рядом, видимые зрителю, без самой задачи.
	Similar(ctx context.Context, taskID int64, verifiedOnly bool, excludeCourseIDs []int64, tierWindow, limit int) ([]*tasksdomain.Task, error)
}

// Course — то, что tasks знает о курсе: его тип (определяет форму задачи).
// Собственный тип модуля (см. platform/composition/bridge).
type Course struct {
	Type tasksdomain.Type
	// Platform — курс для самостоятельного обучения: преподавателя нет, поэтому
	// ручной проверки у его задач быть не может.
	Platform bool
}

// CourseReader и LessonReader — узкие read-порты: tasks знает тип курса и
// проверяет, что урок принадлежит тому же курсу, что и задача, но не
// зависит от courses.Service/lessons.Service целиком.
type CourseReader interface {
	Get(ctx context.Context, id int64) (*Course, error)
}

// Lesson — то, что tasks знает об уроке: к какому курсу он относится.
type Lesson struct {
	CourseID int64
}

// LessonReader — узкий порт на уроки.
type LessonReader interface {
	Get(ctx context.Context, id int64) (*Lesson, error)
}

// ControlRunReader — исход самого свежего контрольного прогона задачи
// заданного вида (см. Волна 2, Блок 4, submissionsdomain.ControlRunKind) —
// мост на submissions.Query, тот же приём, что и duelsport.ProgressReader.
// kind — строкой ("reference"/"empty"/"bypass"), не типом submissions: tasks
// не импортирует submissions (см. CLAUDE.md, правило зависимостей).
type ControlRunReader interface {
	LatestControlRun(ctx context.Context, taskID int64, kind string, since time.Time) (passed, found bool, err error)
}

// UnverifiedTask — задача, которую нельзя выдать студентам: требует
// проверки, но три контрольных прогона не пройдены. NoTestCases — у
// code_judge нет ни одного тест-кейса (прогонять код не по чему).
type UnverifiedTask struct {
	ID          int64
	Title       string
	NoTestCases bool
}

// TierCount — сколько задач одного типа и тира решено (Solved=true) или не
// решено пользователем.
type TierCount struct {
	Type    tasksdomain.Type
	KyuTier *int
	DanTier *int
	Solved  bool
	Count   int
}
