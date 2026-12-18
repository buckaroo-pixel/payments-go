// Package command — операции tasks, которые мутируют состояние.
package command

import (
	"context"
	"errors"
	"strings"
	"time"

	tasksport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/tasks/application/port"
	tasksdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/tasks/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
)

// Service — courses/lessons — узкие read-порты (не их Service целиком) —
// знать тип курса и проверять форму задачи, и не дать привязать задачу к
// уроку из чужого курса. controlRuns — узкий read-порт на submissions (см.
// Волна 2, Блок 4) — исходы контрольных прогонов для Verify.
type Service struct {
	repo        tasksport.Repository
	tx          db.Transactor
	publisher   tasksport.EventPublisher
	courses     tasksport.CourseReader
	lessons     tasksport.LessonReader
	controlRuns tasksport.ControlRunReader
}

func NewService(repo tasksport.Repository, tx db.Transactor, publisher tasksport.EventPublisher, coursesReader tasksport.CourseReader, lessonsReader tasksport.LessonReader, controlRuns tasksport.ControlRunReader) *Service {
	return &Service{repo: repo, tx: tx, publisher: publisher, courses: coursesReader, lessons: lessonsReader, controlRuns: controlRuns}
}

// checkLesson — задача может стать практикой урока только своего же курса
// (иначе прогресс/теория урока рассинхронизируются с курсом, который его
// реально показывает). lessonID == nil — практика ни к какому уроку не
// привязана, проверять нечего.
func (s *Service) checkLesson(ctx context.Context, lessonID *int64, courseID *int64) error {
	if lessonID == nil {
		return nil
	}
	if courseID == nil {
		return apperr.Invalid("миссия вне курса не может быть практикой урока")
	}
	lesson, err := s.lessons.Get(ctx, *lessonID)
	if err != nil {
		return err
	}
	if lesson.CourseID != *courseID {
		return apperr.Invalid("урок принадлежит другому курсу")
	}
	return nil
}

func (s *Service) Create(ctx context.Context, courseID int64, d tasksdomain.Draft) (*tasksdomain.Task, error) {
	course, err := s.courses.Get(ctx, courseID)
	if err != nil {
		return nil, err
	}
	cid := courseID
	if err := s.checkLesson(ctx, d.LessonID, &cid); err != nil {
		return nil, err
	}
	if err := checkPlatformCheckMode(course.Platform, d.CheckMode); err != nil {
		return nil, err
	}

	t, err := tasksdomain.NewTask(course.Type, &cid, d)
	if err != nil {
		return nil, err
	}

	if err := s.tx.WithinTx(ctx, func(q db.Querier) error {
		if err := s.repo.SaveTask(ctx, q, t); err != nil {
			return err
		}
		return s.publisher.Publish(ctx, q, tasksdomain.Created{TaskID: t.ID(), CourseID: t.CourseID(), Slug: t.Slug().String()})
	}); err != nil {
		if errors.Is(err, tasksdomain.ErrSlugExists) {
			return nil, apperr.Conflict(err.Error())
		}
		return nil, err
	}
	return t, nil
}

// CreateStandalone — создаёт "миссию" додзё: задачу без курса, в общем
// каталоге для практики. Тип задачи в этом случае неоткуда унаследовать от
// курса — админ указывает его явно.
func (s *Service) CreateStandalone(ctx context.Context, taskType tasksdomain.Type, d tasksdomain.Draft) (*tasksdomain.Task, error) {
	if !taskType.Valid() {
		return nil, apperr.Invalid("type должен быть code_judge или ssh_sandbox")
	}
	if err := s.checkLesson(ctx, d.LessonID, nil); err != nil {
		return nil, err
	}

	t, err := tasksdomain.NewTask(taskType, nil, d)
	if err != nil {
		return nil, err
	}

	if err := s.tx.WithinTx(ctx, func(q db.Querier) error {
		if err := s.repo.SaveTask(ctx, q, t); err != nil {
			return err
		}
		return s.publisher.Publish(ctx, q, tasksdomain.Created{TaskID: t.ID(), CourseID: nil, Slug: t.Slug().String()})
	}); err != nil {
		if errors.Is(err, tasksdomain.ErrSlugExists) {
			return nil, apperr.Conflict(err.Error())
		}
		return nil, err
	}
	return t, nil
}

func (s *Service) Update(ctx context.Context, id int64, d tasksdomain.Draft) (*tasksdomain.Task, error) {
	t, err := s.repo.FindTaskByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if t == nil {
		return nil, apperr.NotFound("задача не найдена")
	}
	if err := s.checkLesson(ctx, d.LessonID, t.CourseID()); err != nil {
		return nil, err
	}
	if t.CourseID() != nil && d.CheckMode != nil {
		course, err := s.courses.Get(ctx, *t.CourseID())
		if err != nil {
			return nil, err
		}
		if err := checkPlatformCheckMode(course.Platform, d.CheckMode); err != nil {
			return nil, err
		}
	}

	// Тип задачи хранится на ней самой и неизменен после создания (см.
	// Task.Rename) — курс для валидации формы не нужен, поэтому Update
	// работает одинаково и для курсовых задач, и для миссий.
	if err := t.Rename(d); err != nil {
		return nil, err
	}
	if err := s.tx.WithinTx(ctx, func(q db.Querier) error {
		return s.repo.SaveTask(ctx, q, t)
	}); err != nil {
		return nil, err
	}
	return t, nil
}

// SetTier меняет витринный кю/дан-тир задачи независимо от difficulty (см.
// tasksdomain, package doc у kyuTier/danTier) — ровно одно поле непусто.
// Сохраняется отдельно от содержимого (SaveTaskTier): updated_at не
// сдвигается, контрольные прогоны и проверка задачи остаются в силе.
func (s *Service) SetTier(ctx context.Context, id int64, kyuTier, danTier *int) (*tasksdomain.Task, error) {
	t, err := s.repo.FindTaskByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if t == nil {
		return nil, apperr.NotFound("задача не найдена")
	}
	if err := t.SetTier(kyuTier, danTier); err != nil {
		return nil, err
	}
	if err := s.tx.WithinTx(ctx, func(q db.Querier) error {
		return s.repo.SaveTaskTier(ctx, q, t)
	}); err != nil {
		return nil, err
	}
	return t, nil
}

// Verify — задача становится проверенной, когда сошлись все три контрольных
// прогона (см. Волна 2, Блок 4): эталонное решение проходит, пустая попытка
// падает, заведомо обходное решение тоже падает. Задачи, которым проверка
// не нужна (t.RequiresVerification()==false — ручная проверка), уже верны,
// звать этот метод для них незачем (сам Task.Verify это отклонит).
// ControlRun — состояние одного вида контрольного прогона.
type ControlRun struct {
	Kind  tasksdomain.ControlRunKind
	State tasksdomain.ControlRunState
}

// ControlRunStatus — всё, что нужно шлюзу публикации: проверена ли задача и
// что сервер знает о каждом из трёх прогонов. Один источник для счётчика в
// конструкторе и для Verify — счётчик не может показать "3 / 3", когда
// Verify откажет, и наоборот.
type ControlRunStatus struct {
	Verified             bool
	RequiresVerification bool
	Runs                 []ControlRun
}

// Matched — сколько видов прогонов сошлось с ожиданием.
func (st ControlRunStatus) Matched() int {
	n := 0
	for _, r := range st.Runs {
		if r.State == tasksdomain.ControlRunMatched {
			n++
		}
	}
	return n
}

// ControlRunStatus — чтение, но живёт в command-сервисе: ему нужен порт на
// submissions, а query-сервис задач собирается раньше submissions (см.
// composition, tasksEarlyQuery) — перенос создал бы цикл.
func (s *Service) ControlRunStatus(ctx context.Context, id int64) (*ControlRunStatus, error) {
	t, err := s.repo.FindTaskByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if t == nil {
		return nil, apperr.NotFound("задача не найдена")
	}
	return s.controlRunStatus(ctx, t)
}

// controlRunStatus — прогоны считаются только сделанные после последнего
// изменения задачи (правка тест-кейсов её сохраняет и сдвигает updated_at):
// прогоны старого чекера новый не проверяют.
func (s *Service) controlRunStatus(ctx context.Context, t *tasksdomain.Task) (*ControlRunStatus, error) {
	st := &ControlRunStatus{Verified: t.Verified(), RequiresVerification: t.RequiresVerification(), Runs: make([]ControlRun, 0, len(tasksdomain.ControlRunKinds))}
	for _, kind := range tasksdomain.ControlRunKinds {
		passed, found, err := s.controlRuns.LatestControlRun(ctx, t.ID(), string(kind), t.UpdatedAt())
		if err != nil {
			return nil, err
		}
		st.Runs = append(st.Runs, ControlRun{Kind: kind, State: tasksdomain.EvaluateControlRun(kind, found, passed)})
	}
	return st, nil
}

// Verify идемпотентен: уже проверенная задача (двойной клик, повтор
// запроса) возвращается как есть — без повторной проверки прогонов и без
// ошибки.
func (s *Service) Verify(ctx context.Context, id int64) (*tasksdomain.Task, error) {
	t, err := s.repo.FindTaskByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if t == nil {
		return nil, apperr.NotFound("задача не найдена")
	}
	if t.Verified() {
		return t, nil
	}

	status, err := s.controlRunStatus(ctx, t)
	if err != nil {
		return nil, err
	}
	var missing []string
	for _, r := range status.Runs {
		if r.State == tasksdomain.ControlRunMatched {
			continue
		}
		switch r.Kind {
		case tasksdomain.ControlRunReference:
			missing = append(missing, "эталонное решение должно пройти")
		case tasksdomain.ControlRunEmpty:
			missing = append(missing, "пустая попытка должна упасть")
		case tasksdomain.ControlRunBypass:
			missing = append(missing, "обходное решение должно упасть")
		}
	}
	if len(missing) > 0 {
		return nil, apperr.Invalid("не сошлись контрольные прогоны: " + strings.Join(missing, "; "))
	}

	if err := t.Verify(time.Now()); err != nil {
		return nil, err
	}
	var marked bool
	if err := s.tx.WithinTx(ctx, func(q db.Querier) error {
		var err error
		marked, err = s.repo.MarkVerified(ctx, q, t.ID(), *t.VerifiedAt(), t.UpdatedAt())
		return err
	}); err != nil {
		return nil, err
	}
	if !marked {
		fresh, err := s.repo.FindTaskByID(ctx, id)
		if err != nil {
			return nil, err
		}
		if fresh != nil && fresh.Verified() {
			return fresh, nil // проверил параллельный запрос
		}
		return nil, apperr.Conflict("задачу изменили во время проверки — прогоните контрольные прогоны заново")
	}
	return t, nil
}

// SetTags заменяет полный набор тегов задачи; теги сначала приводятся к
// единому виду (tasksdomain.NormalizeTags), невалидный набор отклоняется
// целиком, до похода в базу.
func (s *Service) SetTags(ctx context.Context, taskID int64, tags []string) error {
	tags, err := tasksdomain.NormalizeTags(tags)
	if err != nil {
		return err
	}
	t, err := s.repo.FindTaskByID(ctx, taskID)
	if err != nil {
		return err
	}
	if t == nil {
		return apperr.NotFound("задача не найдена")
	}
	return s.tx.WithinTx(ctx, func(q db.Querier) error {
		return s.repo.SetTaskTags(ctx, q, taskID, tags)
	})
}

func (s *Service) Delete(ctx context.Context, id int64) error {
	found, err := s.repo.DeleteTask(ctx, id)
	if err != nil {
		return err
	}
	if !found {
		return apperr.NotFound("задача не найдена")
	}
	return nil
}

// --- TestCase ---

func (s *Service) AddTestCase(ctx context.Context, taskID int64, name, input, expectedOutput string, hidden bool) (*tasksdomain.TestCase, error) {
	t, err := s.repo.FindTaskByID(ctx, taskID)
	if err != nil {
		return nil, err
	}
	if t == nil {
		return nil, apperr.NotFound("задача не найдена")
	}
	if t.LanguageID() == nil {
		return nil, apperr.Invalid("тест-кейсы применимы только к задачам курса code_judge")
	}

	c, err := tasksdomain.NewTestCase(taskID, name, input, expectedOutput, hidden)
	if err != nil {
		return nil, err
	}
	if err := s.repo.SaveTestCase(ctx, c); err != nil {
		return nil, err
	}
	if err := s.unverify(ctx, t); err != nil {
		return nil, err
	}
	return c, nil
}

func (s *Service) UpdateTestCase(ctx context.Context, id int64, name, input, expectedOutput string, hidden bool) (*tasksdomain.TestCase, error) {
	if expectedOutput == "" {
		return nil, apperr.Invalid("expected_output обязателен")
	}
	c, err := s.repo.FindTestCaseByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if c == nil {
		return nil, apperr.NotFound("тест-кейс не найден")
	}
	if err := c.Update(name, input, expectedOutput, hidden); err != nil {
		return nil, err
	}
	if err := s.repo.SaveTestCase(ctx, c); err != nil {
		return nil, err
	}
	t, err := s.repo.FindTaskByID(ctx, c.TaskID())
	if err != nil {
		return nil, err
	}
	if err := s.unverify(ctx, t); err != nil {
		return nil, err
	}
	return c, nil
}

func (s *Service) DeleteTestCase(ctx context.Context, id int64) error {
	c, err := s.repo.FindTestCaseByID(ctx, id)
	if err != nil {
		return err
	}
	if c == nil {
		return apperr.NotFound("тест-кейс не найден")
	}
	if found, err := s.repo.DeleteTestCase(ctx, id); err != nil {
		return err
	} else if !found {
		return apperr.NotFound("тест-кейс не найден")
	}
	t, err := s.repo.FindTaskByID(ctx, c.TaskID())
	if err != nil {
		return err
	}
	return s.unverify(ctx, t)
}

// unverify — тест-кейсы изменились, старые контрольные прогоны для code_judge
// задачи больше ничего не доказывают (см. Волна 2, Блок 4, tasksdomain,
// Task.Unverify). t может быть nil, если задачу удалили в этой же гонке —
// тогда снимать нечего.
func (s *Service) unverify(ctx context.Context, t *tasksdomain.Task) error {
	if t == nil {
		return nil
	}
	t.Unverify()
	return s.tx.WithinTx(ctx, func(q db.Querier) error {
		return s.repo.SaveTask(ctx, q, t)
	})
}

// React — оценка задачи пользователем («нравится»/«не нравится»/снять):
// итоговое состояние, повтор ничего не меняет. Видимость задачи для
// студента (проверена ли) проверяет HTTP-слой, как и у GET /tasks/{id}.
func (s *Service) React(ctx context.Context, taskID, userID int64, r tasksdomain.Reaction) (tasksdomain.ReactionSummary, error) {
	t, err := s.repo.FindTaskByID(ctx, taskID)
	if err != nil {
		return tasksdomain.ReactionSummary{}, err
	}
	if t == nil {
		return tasksdomain.ReactionSummary{}, apperr.NotFound("задача не найдена")
	}
	if err := s.repo.SetReaction(ctx, taskID, userID, r); err != nil {
		return tasksdomain.ReactionSummary{}, err
	}
	return s.repo.ReactionSummary(ctx, taskID, userID)
}

// checkPlatformCheckMode: у платформенного курса нет преподавателя, а ручную
// проверку разбирает именно он — такая сдача повисла бы в очереди, которую
// никто не видит (то же правило, что у миссий вне курса).
func checkPlatformCheckMode(platform bool, mode *tasksdomain.CheckMode) error {
	if platform && mode != nil && *mode == tasksdomain.CheckModeManual {
		return apperr.Invalid("у платформенного курса нет преподавателя: ручная проверка недоступна, выберите автоматическую")
	}
	return nil
}
