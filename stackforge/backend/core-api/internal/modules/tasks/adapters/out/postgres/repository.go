// Package postgres — реализация tasksport.Repository поверх Postgres.
package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	tasksport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/tasks/application/port"
	tasksdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/tasks/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
)

type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

var _ tasksport.Repository = (*Repository)(nil)

// --- Task ---

// q — обычный *pgxpool.Pool вне транзакции или pgx.Tx, когда сохранение
// должно закоммититься вместе с записью в outbox.
func (r *Repository) SaveTask(ctx context.Context, q db.Querier, t *tasksdomain.Task) error {
	checkMode := (*string)(t.CheckMode())

	if t.ID() == 0 {
		const query = `
			INSERT INTO core.tasks (course_id, type, lesson_id, slug, title, description, difficulty, language_id, cpu_time_limit, check_mode, checker_script, diagnostic_script, sandbox_ttl_minutes, kyu_tier, dan_tier, verified_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16)
			RETURNING id, created_at, updated_at`
		var id int64
		var createdAt, updatedAt = t.CreatedAt(), t.UpdatedAt()
		err := q.QueryRow(ctx, query, t.CourseID(), string(t.Type()), t.LessonID(), t.Slug().String(), t.Title(), t.Description(), string(t.Difficulty()), t.LanguageID(), t.CPUTimeLimit(), checkMode, t.CheckerScript(), t.DiagnosticScript(), t.SandboxTTLMinutes(), t.KyuTier(), t.DanTier(), t.VerifiedAt()).
			Scan(&id, &createdAt, &updatedAt)
		if err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" {
				return tasksdomain.ErrSlugExists
			}
			return fmt.Errorf("создание задачи %q: %w", t.Slug(), err)
		}
		t.MarkPersisted(id, createdAt, updatedAt)
		return nil
	}

	const query = `
		UPDATE core.tasks
		SET title = $2, description = $3, difficulty = $4, lesson_id = $5, language_id = $6, cpu_time_limit = $7, check_mode = $8, checker_script = $9, diagnostic_script = $10, sandbox_ttl_minutes = $11, kyu_tier = $12, dan_tier = $13, verified_at = $14, updated_at = now()
		WHERE id = $1
		RETURNING updated_at`
	var updatedAt = t.UpdatedAt()
	err := q.QueryRow(ctx, query, t.ID(), t.Title(), t.Description(), string(t.Difficulty()), t.LessonID(), t.LanguageID(), t.CPUTimeLimit(), checkMode, t.CheckerScript(), t.DiagnosticScript(), t.SandboxTTLMinutes(), t.KyuTier(), t.DanTier(), t.VerifiedAt()).Scan(&updatedAt)
	if err != nil {
		return fmt.Errorf("обновление задачи %d: %w", t.ID(), err)
	}
	t.MarkPersisted(t.ID(), t.CreatedAt(), updatedAt)
	return nil
}

// SaveTaskTier — см. порт: updated_at не трогаем намеренно.
func (r *Repository) SaveTaskTier(ctx context.Context, q db.Querier, t *tasksdomain.Task) error {
	const query = `UPDATE core.tasks SET kyu_tier = $2, dan_tier = $3 WHERE id = $1`
	if _, err := q.Exec(ctx, query, t.ID(), t.KyuTier(), t.DanTier()); err != nil {
		return fmt.Errorf("обновление тира задачи %d: %w", t.ID(), err)
	}
	return nil
}

// MarkVerified — см. порт.
func (r *Repository) MarkVerified(ctx context.Context, q db.Querier, id int64, at, expectedUpdatedAt time.Time) (bool, error) {
	tag, err := q.Exec(ctx, `UPDATE core.tasks SET verified_at = $2 WHERE id = $1 AND updated_at = $3 AND verified_at IS NULL`, id, at, expectedUpdatedAt)
	if err != nil {
		return false, fmt.Errorf("отметка проверки задачи %d: %w", id, err)
	}
	return tag.RowsAffected() == 1, nil
}

func (r *Repository) FindTaskByID(ctx context.Context, id int64) (*tasksdomain.Task, error) {
	const query = `
		SELECT id, course_id, type, lesson_id, slug, title, description, difficulty, language_id, cpu_time_limit, check_mode, checker_script, diagnostic_script, sandbox_ttl_minutes, kyu_tier, dan_tier, verified_at, created_at, updated_at
		FROM core.tasks
		WHERE id = $1`
	return r.scanTask(r.pool.QueryRow(ctx, query, id))
}

func (r *Repository) ListTasksByCourse(ctx context.Context, courseID int64) ([]*tasksdomain.Task, error) {
	const query = `
		SELECT id, course_id, type, lesson_id, slug, title, description, difficulty, language_id, cpu_time_limit, check_mode, checker_script, diagnostic_script, sandbox_ttl_minutes, kyu_tier, dan_tier, verified_at, created_at, updated_at
		FROM core.tasks
		WHERE course_id = $1
		ORDER BY created_at`

	rows, err := r.pool.Query(ctx, query, courseID)
	if err != nil {
		return nil, fmt.Errorf("список задач курса %d: %w", courseID, err)
	}
	defer rows.Close()

	var list []*tasksdomain.Task
	for rows.Next() {
		t, err := r.scanTask(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, t)
	}
	return list, rows.Err()
}

// ListTasksByIDs — батч вместо N обращений (задачи целиком; очкам додзё
// хватает сложности — для них ListDifficultiesByIDs).
func (r *Repository) ListTasksByIDs(ctx context.Context, ids []int64) ([]*tasksdomain.Task, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	const query = `
		SELECT id, course_id, type, lesson_id, slug, title, description, difficulty, language_id, cpu_time_limit, check_mode, checker_script, diagnostic_script, sandbox_ttl_minutes, kyu_tier, dan_tier, verified_at, created_at, updated_at
		FROM core.tasks
		WHERE id = ANY($1)`

	rows, err := r.pool.Query(ctx, query, ids)
	if err != nil {
		return nil, fmt.Errorf("список задач по id: %w", err)
	}
	defer rows.Close()

	var list []*tasksdomain.Task
	for rows.Next() {
		t, err := r.scanTask(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, t)
	}
	return list, rows.Err()
}

// ListDifficultiesByIDs — см. application/port.
func (r *Repository) ListDifficultiesByIDs(ctx context.Context, ids []int64) (map[int64]tasksdomain.Difficulty, error) {
	out := make(map[int64]tasksdomain.Difficulty, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := r.pool.Query(ctx, `SELECT id, difficulty FROM core.tasks WHERE id = ANY($1)`, ids)
	if err != nil {
		return nil, fmt.Errorf("сложность задач по id: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var d string
		if err := rows.Scan(&id, &d); err != nil {
			return nil, fmt.Errorf("чтение сложности задачи: %w", err)
		}
		out[id] = tasksdomain.Difficulty(d)
	}
	return out, rows.Err()
}

// Search — поиск по названию и описанию (триграммные индексы, миграция
// 000038), ранжирование как у курсов. verifiedOnly скрывает непроверенные
// задачи, excludeCourseIDs — задачи перечисленных курсов (черновики);
// миссии (course_id IS NULL) исключением не задеваются.
func (r *Repository) Search(ctx context.Context, q string, verifiedOnly bool, excludeCourseIDs []int64, limit int) ([]*tasksdomain.Task, error) {
	contains, prefix := db.LikePatterns(q)
	if excludeCourseIDs == nil {
		excludeCourseIDs = []int64{}
	}
	// Кандидаты ограничены (см. courses.Repository.Search): сначала
	// префиксные/точные совпадения названия, затем остальные.
	const query = `
		WITH cand AS (
			(SELECT id FROM core.tasks
			 WHERE lower(title) LIKE lower($3) AND (NOT $4 OR verified_at IS NOT NULL) AND (course_id IS NULL OR course_id <> ALL($5)) LIMIT 100)
			UNION
			(SELECT id FROM core.tasks
			 WHERE (title ILIKE $2 OR description ILIKE $2) AND (NOT $4 OR verified_at IS NOT NULL) AND (course_id IS NULL OR course_id <> ALL($5)) LIMIT 400)
		)
		SELECT id, course_id, type, lesson_id, slug, title, description, difficulty, language_id, cpu_time_limit, check_mode, checker_script, diagnostic_script, sandbox_ttl_minutes, kyu_tier, dan_tier, verified_at, created_at, updated_at
		FROM core.tasks
		WHERE id IN (SELECT id FROM cand)
		ORDER BY (lower(title) = lower($1)) DESC, (title ILIKE $3) DESC, similarity(title, $1) DESC, id
		LIMIT $6`
	rows, err := r.pool.Query(ctx, query, q, contains, prefix, verifiedOnly, excludeCourseIDs, limit)
	if err != nil {
		return nil, fmt.Errorf("поиск задач: %w", err)
	}
	defer rows.Close()
	list := []*tasksdomain.Task{}
	for rows.Next() {
		t, err := r.scanTask(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, t)
	}
	return list, rows.Err()
}

// ListAll — все задачи без фильтра (курсовые и миссии разом).
func (r *Repository) ListAll(ctx context.Context) ([]*tasksdomain.Task, error) {
	const query = `
		SELECT id, course_id, type, lesson_id, slug, title, description, difficulty, language_id, cpu_time_limit, check_mode, checker_script, diagnostic_script, sandbox_ttl_minutes, kyu_tier, dan_tier, verified_at, created_at, updated_at
		FROM core.tasks
		ORDER BY id`

	rows, err := r.pool.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("список всех задач: %w", err)
	}
	defer rows.Close()

	var list []*tasksdomain.Task
	for rows.Next() {
		t, err := r.scanTask(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, t)
	}
	return list, rows.Err()
}

// ListTasksByLesson — практика конкретного урока, используется
// platform/httpserver.handleGetLesson для сборки детального ответа по уроку.
func (r *Repository) ListTasksByLesson(ctx context.Context, lessonID int64) ([]*tasksdomain.Task, error) {
	const query = `
		SELECT id, course_id, type, lesson_id, slug, title, description, difficulty, language_id, cpu_time_limit, check_mode, checker_script, diagnostic_script, sandbox_ttl_minutes, kyu_tier, dan_tier, verified_at, created_at, updated_at
		FROM core.tasks
		WHERE lesson_id = $1
		ORDER BY created_at`

	rows, err := r.pool.Query(ctx, query, lessonID)
	if err != nil {
		return nil, fmt.Errorf("список задач урока %d: %w", lessonID, err)
	}
	defer rows.Close()

	var list []*tasksdomain.Task
	for rows.Next() {
		t, err := r.scanTask(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, t)
	}
	return list, rows.Err()
}

// ListTaskIDsGroupedByLesson — id задач курса по урокам, одним запросом
// (см. package doc в application/port).
func (r *Repository) ListTaskIDsGroupedByLesson(ctx context.Context, courseID int64) (map[int64][]int64, error) {
	const query = `
		SELECT lesson_id, id
		FROM core.tasks
		WHERE course_id = $1 AND lesson_id IS NOT NULL
		ORDER BY lesson_id, created_at`

	rows, err := r.pool.Query(ctx, query, courseID)
	if err != nil {
		return nil, fmt.Errorf("id задач по урокам курса %d: %w", courseID, err)
	}
	defer rows.Close()

	result := make(map[int64][]int64)
	for rows.Next() {
		var lessonID, taskID int64
		if err := rows.Scan(&lessonID, &taskID); err != nil {
			return nil, fmt.Errorf("чтение задачи урока: %w", err)
		}
		result[lessonID] = append(result[lessonID], taskID)
	}
	return result, rows.Err()
}

// ListLessonTaskIDsByCourses — см. application/port.
func (r *Repository) ListLessonTaskIDsByCourses(ctx context.Context, courseIDs []int64) (map[int64]map[int64][]int64, error) {
	result := make(map[int64]map[int64][]int64, len(courseIDs))
	if len(courseIDs) == 0 {
		return result, nil
	}
	rows, err := r.pool.Query(ctx, `
		SELECT course_id, lesson_id, id
		FROM core.tasks
		WHERE course_id = ANY($1) AND lesson_id IS NOT NULL
		ORDER BY course_id, lesson_id, created_at`, courseIDs)
	if err != nil {
		return nil, fmt.Errorf("id задач по урокам курсов: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var courseID, lessonID, taskID int64
		if err := rows.Scan(&courseID, &lessonID, &taskID); err != nil {
			return nil, fmt.Errorf("чтение задачи урока: %w", err)
		}
		byLesson := result[courseID]
		if byLesson == nil {
			byLesson = make(map[int64][]int64)
			result[courseID] = byLesson
		}
		byLesson[lessonID] = append(byLesson[lessonID], taskID)
	}
	return result, rows.Err()
}

// ListIDsByLessons — см. application/port.
func (r *Repository) ListIDsByLessons(ctx context.Context, lessonIDs []int64) ([]int64, error) {
	ids := make([]int64, 0)
	if len(lessonIDs) == 0 {
		return ids, nil
	}
	rows, err := r.pool.Query(ctx, `SELECT id FROM core.tasks WHERE lesson_id = ANY($1)`, lessonIDs)
	if err != nil {
		return nil, fmt.Errorf("id задач уроков: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("чтение id задачи урока: %w", err)
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (r *Repository) DeleteTask(ctx context.Context, id int64) (bool, error) {
	tag, err := r.pool.Exec(ctx, `DELETE FROM core.tasks WHERE id = $1`, id)
	if err != nil {
		return false, fmt.Errorf("удаление задачи %d: %w", id, err)
	}
	return tag.RowsAffected() > 0, nil
}

// --- Tags ---

// SetTaskTags заменяет полный набор тегов задачи: удаляет старые связи и
// заново упсертит каждый тег по имени (core.tags.name уникален) — теги
// переиспользуются между задачами, а не создаются заново на каждой связи.
func (r *Repository) SetTaskTags(ctx context.Context, q db.Querier, taskID int64, tags []string) error {
	if _, err := q.Exec(ctx, `DELETE FROM core.task_tags WHERE task_id = $1`, taskID); err != nil {
		return fmt.Errorf("очистка тегов задачи %d: %w", taskID, err)
	}

	seen := make(map[string]bool, len(tags))
	for _, name := range tags {
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true

		var tagID int64
		const upsertQuery = `
			INSERT INTO core.tags (name) VALUES ($1)
			ON CONFLICT (name) DO UPDATE SET name = EXCLUDED.name
			RETURNING id`
		if err := q.QueryRow(ctx, upsertQuery, name).Scan(&tagID); err != nil {
			return fmt.Errorf("upsert тега %q: %w", name, err)
		}

		const linkQuery = `INSERT INTO core.task_tags (task_id, tag_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`
		if _, err := q.Exec(ctx, linkQuery, taskID, tagID); err != nil {
			return fmt.Errorf("привязка тега %q к задаче %d: %w", name, taskID, err)
		}
	}
	return nil
}

func (r *Repository) ListTagsByTask(ctx context.Context, taskID int64) ([]string, error) {
	const query = `
		SELECT t.name FROM core.tags t
		JOIN core.task_tags tt ON tt.tag_id = t.id
		WHERE tt.task_id = $1
		ORDER BY t.name`
	rows, err := r.pool.Query(ctx, query, taskID)
	if err != nil {
		return nil, fmt.Errorf("список тегов задачи %d: %w", taskID, err)
	}
	defer rows.Close()

	// [] для задачи без тегов, не nil — ответ PUT /tasks/{id}/tags отдаёт
	// этот срез как есть, коллекция в JSON не должна быть null.
	tags := make([]string, 0)
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, fmt.Errorf("чтение тега: %w", err)
		}
		tags = append(tags, name)
	}
	return tags, rows.Err()
}

func (r *Repository) TestCaseCountsBatch(ctx context.Context, taskIDs []int64) (map[int64]int, error) {
	result := make(map[int64]int, len(taskIDs))
	if len(taskIDs) == 0 {
		return result, nil
	}
	const query = `
		SELECT task_id, count(*) FROM core.test_cases
		WHERE task_id = ANY($1)
		GROUP BY task_id`
	rows, err := r.pool.Query(ctx, query, taskIDs)
	if err != nil {
		return nil, fmt.Errorf("подсчёт тест-кейсов: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var taskID int64
		var count int
		if err := rows.Scan(&taskID, &count); err != nil {
			return nil, fmt.Errorf("чтение счётчика тест-кейсов: %w", err)
		}
		result[taskID] = count
	}
	return result, rows.Err()
}

func (r *Repository) ListTagsByTasks(ctx context.Context, taskIDs []int64) (map[int64][]string, error) {
	result := make(map[int64][]string, len(taskIDs))
	if len(taskIDs) == 0 {
		return result, nil
	}
	const query = `
		SELECT tt.task_id, t.name FROM core.tags t
		JOIN core.task_tags tt ON tt.tag_id = t.id
		WHERE tt.task_id = ANY($1)
		ORDER BY t.name`
	rows, err := r.pool.Query(ctx, query, taskIDs)
	if err != nil {
		return nil, fmt.Errorf("список тегов задач: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var taskID int64
		var name string
		if err := rows.Scan(&taskID, &name); err != nil {
			return nil, fmt.Errorf("чтение тега: %w", err)
		}
		result[taskID] = append(result[taskID], name)
	}
	return result, rows.Err()
}

type rowScanner interface {
	Scan(dest ...any) error
}

func (r *Repository) scanTask(row rowScanner) (*tasksdomain.Task, error) {
	var id int64
	var courseID *int64
	var taskType, slug, title, description, difficulty string
	var lessonID *int64
	var languageID *int
	var cpuTimeLimit *float64
	var checkMode *string
	var checkerScript, diagnosticScript *string
	var sandboxTTLMinutes *int
	var kyuTier, danTier *int
	var verifiedAt *time.Time
	var createdAt, updatedAt time.Time
	err := row.Scan(&id, &courseID, &taskType, &lessonID, &slug, &title, &description, &difficulty, &languageID, &cpuTimeLimit, &checkMode, &checkerScript, &diagnosticScript, &sandboxTTLMinutes, &kyuTier, &danTier, &verifiedAt, &createdAt, &updatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("чтение задачи: %w", err)
	}
	return tasksdomain.Hydrate(
		id, courseID, tasksdomain.Type(taskType), lessonID, tasksdomain.Slug(slug), title, description,
		tasksdomain.Difficulty(difficulty), languageID, cpuTimeLimit, (*tasksdomain.CheckMode)(checkMode), checkerScript, diagnosticScript,
		sandboxTTLMinutes, kyuTier, danTier, verifiedAt, createdAt, updatedAt,
	), nil
}

// --- TestCase ---

func (r *Repository) SaveTestCase(ctx context.Context, c *tasksdomain.TestCase) error {
	name := nullableString(c.Name())
	if c.ID() == 0 {
		const query = `
			INSERT INTO core.test_cases (task_id, name, input, expected_output, hidden)
			VALUES ($1, $2, $3, $4, $5)
			RETURNING id`
		var id int64
		if err := r.pool.QueryRow(ctx, query, c.TaskID(), name, c.Input(), c.ExpectedOutput(), c.Hidden()).Scan(&id); err != nil {
			return fmt.Errorf("создание тест-кейса задачи %d: %w", c.TaskID(), err)
		}
		c.MarkPersisted(id)
		return nil
	}

	const query = `UPDATE core.test_cases SET name = $2, input = $3, expected_output = $4, hidden = $5 WHERE id = $1`
	if _, err := r.pool.Exec(ctx, query, c.ID(), name, c.Input(), c.ExpectedOutput(), c.Hidden()); err != nil {
		return fmt.Errorf("обновление тест-кейса %d: %w", c.ID(), err)
	}
	return nil
}

func (r *Repository) FindTestCaseByID(ctx context.Context, id int64) (*tasksdomain.TestCase, error) {
	const query = `SELECT id, task_id, name, input, expected_output, hidden FROM core.test_cases WHERE id = $1`
	var cid, taskID int64
	var name, input, expectedOutput *string
	var hidden bool
	err := r.pool.QueryRow(ctx, query, id).Scan(&cid, &taskID, &name, &input, &expectedOutput, &hidden)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("получение тест-кейса %d: %w", id, err)
	}
	return tasksdomain.HydrateTestCase(cid, taskID, stringOrEmpty(name), stringOrEmpty(input), stringOrEmpty(expectedOutput), hidden), nil
}

func (r *Repository) ListTestCasesByTask(ctx context.Context, taskID int64) ([]*tasksdomain.TestCase, error) {
	const query = `
		SELECT id, task_id, name, input, expected_output, hidden
		FROM core.test_cases
		WHERE task_id = $1
		ORDER BY id`

	rows, err := r.pool.Query(ctx, query, taskID)
	if err != nil {
		return nil, fmt.Errorf("список тест-кейсов задачи %d: %w", taskID, err)
	}
	defer rows.Close()

	var list []*tasksdomain.TestCase
	for rows.Next() {
		var id, tid int64
		var name, input, expectedOutput *string
		var hidden bool
		if err := rows.Scan(&id, &tid, &name, &input, &expectedOutput, &hidden); err != nil {
			return nil, fmt.Errorf("чтение тест-кейса: %w", err)
		}
		list = append(list, tasksdomain.HydrateTestCase(id, tid, stringOrEmpty(name), stringOrEmpty(input), stringOrEmpty(expectedOutput), hidden))
	}
	return list, rows.Err()
}

// nullableString — пустая строка становится NULL в БД: разница между
// "имя не задано" и "имя — пустая строка" фронту не нужна, а NULL честнее
// отражает "витринное имя не проставили".
func nullableString(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func stringOrEmpty(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func (r *Repository) DeleteTestCase(ctx context.Context, id int64) (bool, error) {
	tag, err := r.pool.Exec(ctx, `DELETE FROM core.test_cases WHERE id = $1`, id)
	if err != nil {
		return false, fmt.Errorf("удаление тест-кейса %d: %w", id, err)
	}
	return tag.RowsAffected() > 0, nil
}
