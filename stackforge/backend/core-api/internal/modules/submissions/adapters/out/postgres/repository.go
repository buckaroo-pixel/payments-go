// Package postgres — реализация submissionsport.Repository поверх Postgres.
package postgres

import (
	"context"
	"errors"
	"fmt"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/scope"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	submissionsport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/submissions/application/port"
	submissionsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/submissions/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
)

type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

var _ submissionsport.Repository = (*Repository)(nil)

// Save сохраняет агрегат целиком: без id — вставляет новую строку, иначе
// обновляет существующую (статус/output/graded_by/grade_comment — то, что
// реально меняется после создания).
func (r *Repository) Save(ctx context.Context, q db.Querier, s *submissionsdomain.Submission) error {
	if s.ID() == 0 {
		const query = `
			INSERT INTO core.submissions (task_id, user_id, status, code, output, graded_by, duel_id, dry_run, control_run_kind, language_id)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
			RETURNING id, created_at, updated_at`
		var id int64
		var createdAt, updatedAt = s.CreatedAt(), s.UpdatedAt()
		err := q.QueryRow(ctx, query, s.TaskID(), s.UserID(), s.Status(), s.Code(), s.Output(), s.GradedBy(), s.DuelID(), s.DryRun(), s.ControlRunKind(), s.LanguageID()).
			Scan(&id, &createdAt, &updatedAt)
		if err != nil {
			return fmt.Errorf("создание сабмита (task=%d, user=%d): %w", s.TaskID(), s.UserID(), err)
		}
		s.MarkPersisted(id, createdAt, updatedAt)
		return nil
	}

	// Обновление после создания — только ручная оценка (Grade), и только
	// из manual_review: условие в WHERE — атомарный переход. Две оценки
	// одного сабмита (два проверяющих, двойной клик) не проходят обе — иначе
	// каждая опубликовала бы свой Graded: два уведомления студенту, второй
	// вердикт поверх первого.
	const query = `
		UPDATE core.submissions
		SET status = $2, output = $3, graded_by = $4, grade_comment = $5, updated_at = now()
		WHERE id = $1 AND status = $6
		RETURNING updated_at`
	var updatedAt = s.UpdatedAt()
	err := q.QueryRow(ctx, query, s.ID(), s.Status(), s.Output(), s.GradedBy(), s.GradeComment(), submissionsdomain.StatusManualReview).Scan(&updatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return submissionsport.ErrAlreadyGraded
	}
	if err != nil {
		return fmt.Errorf("обновление сабмита %d: %w", s.ID(), err)
	}
	s.MarkPersisted(s.ID(), s.CreatedAt(), updatedAt)
	return nil
}

func (r *Repository) FindByID(ctx context.Context, id int64) (*submissionsdomain.Submission, error) {
	const query = `
		SELECT id, task_id, user_id, status, code, output, graded_by, grade_comment, duel_id, dry_run, control_run_kind, created_at, updated_at, language_id
		FROM core.submissions
		WHERE id = $1`
	return r.scanOne(r.pool.QueryRow(ctx, query, id))
}

// ListByUser и ListByTask растут вместе с использованием платформы
// (история попыток студента, очередь сабмитов на проверку) — поэтому оба
// пагинированы, в отличие от списков курсов/задач, которые ведёт команда
// платформы и которые остаются небольшими. Keyset (cursor), не OFFSET: с
// ростом истории OFFSET заставлял бы БД каждый раз физически прочитывать и
// отбрасывать cursor строк, деградируя линейно; id < cursor сразу бьёт в
// индекс (user_id, id DESC)/(task_id, id DESC) — см. миграцию 000009.
// total_count — отдельным COUNT(*) по тому же индексу (courseID/taskID —
// ведущая колонка), не оконной функцией: та молча даёт 0, если keyset ушёл
// за пределы данных и строк не вернулось вовсе.
func (r *Repository) ListByUser(ctx context.Context, userID int64, limit int, cursor int64) ([]*submissionsdomain.Submission, int, error) {
	total, err := r.count(ctx, "WHERE user_id = $1", userID)
	if err != nil {
		return nil, 0, err
	}
	const query = `
		SELECT id, task_id, user_id, status, code, output, graded_by, grade_comment, duel_id, dry_run, control_run_kind, created_at, updated_at, language_id
		FROM core.submissions
		WHERE user_id = $1 AND ($3 = 0 OR id < $3)
		ORDER BY id DESC
		LIMIT $2`
	items, err := r.list(ctx, query, userID, limit, cursor)
	return items, total, err
}

// ListByTask — userID сужает до попыток одного студента, status — до
// конкретного статуса (см. package doc в application/port); оба nil не
// фильтруют — тот же WHERE task_id, что и у очереди проверки.
func (r *Repository) ListByTask(ctx context.Context, taskID int64, userID *int64, only scope.Filter, status *submissionsdomain.Status, limit int, cursor int64) ([]*submissionsdomain.Submission, int, error) {
	const countQuery = `
		SELECT count(*) FROM core.submissions
		WHERE task_id = $1 AND ($2::bigint IS NULL OR user_id = $2) AND ($3::text IS NULL OR status = $3)
		  AND (NOT $4::boolean OR user_id = ANY($5::bigint[]))`
	var total int
	if err := r.pool.QueryRow(ctx, countQuery, taskID, userID, status, only.Restrict, only.IDs).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("подсчёт сабмитов задачи %d: %w", taskID, err)
	}
	const query = `
		SELECT id, task_id, user_id, status, code, output, graded_by, grade_comment, duel_id, dry_run, control_run_kind, created_at, updated_at, language_id
		FROM core.submissions
		WHERE task_id = $1 AND ($4::bigint IS NULL OR user_id = $4) AND ($5::text IS NULL OR status = $5) AND ($3 = 0 OR id < $3)
		  AND (NOT $6::boolean OR user_id = ANY($7::bigint[]))
		ORDER BY id DESC
		LIMIT $2`
	items, err := r.list(ctx, query, taskID, limit, cursor, userID, status, only.Restrict, only.IDs)
	return items, total, err
}

// ListPassedByUserAndTask — какими из своих сабмитов по конкретной задаче
// пользователь может подкрепить комментарий (см. comments, Create): только
// зачтённые сдачи, пробный запуск — не зачёт.
// Небольшой список (число попыток одного человека по одной задаче),
// пагинация не нужна — в отличие от ListByUser/ListByTask.
func (r *Repository) ListPassedByUserAndTask(ctx context.Context, userID, taskID int64) ([]*submissionsdomain.Submission, error) {
	const query = `
		SELECT id, task_id, user_id, status, code, output, graded_by, grade_comment, duel_id, dry_run, control_run_kind, created_at, updated_at, language_id
		FROM core.submissions
		WHERE user_id = $1 AND task_id = $2 AND status = $3 AND NOT dry_run
		ORDER BY id DESC`
	return r.list(ctx, query, userID, taskID, submissionsdomain.StatusPassed)
}

// FindLatestByUserAndTask — последний сабмит независимо от статуса (см.
// package doc в application/port).
func (r *Repository) FindLatestByUserAndTask(ctx context.Context, userID, taskID int64) (*submissionsdomain.Submission, error) {
	const query = `
		SELECT id, task_id, user_id, status, code, output, graded_by, grade_comment, duel_id, dry_run, control_run_kind, created_at, updated_at, language_id
		FROM core.submissions
		WHERE user_id = $1 AND task_id = $2
		ORDER BY id DESC
		LIMIT 1`
	return r.scanOne(r.pool.QueryRow(ctx, query, userID, taskID))
}

// manualReviewLockSpace — пространство advisory-блокировок ручной отправки.
const manualReviewLockSpace = 17007

func (r *Repository) FindRecentManualReview(ctx context.Context, q db.Querier, userID, taskID int64, since time.Time) (*submissionsdomain.Submission, error) {
	if _, err := q.Exec(ctx, `SELECT pg_advisory_xact_lock($1, hashtext($2::bigint || ':' || $3::bigint))`, manualReviewLockSpace, userID, taskID); err != nil {
		return nil, fmt.Errorf("блокировка ручной отправки: %w", err)
	}
	const query = `
		SELECT id, task_id, user_id, status, code, output, graded_by, grade_comment, duel_id, dry_run, control_run_kind, created_at, updated_at, language_id
		FROM core.submissions
		WHERE user_id = $1 AND task_id = $2 AND status = $3 AND created_at >= $4
		ORDER BY id DESC
		LIMIT 1`
	return r.scanOne(q.QueryRow(ctx, query, userID, taskID, submissionsdomain.StatusManualReview, since))
}

func (r *Repository) count(ctx context.Context, whereClause string, arg any) (int, error) {
	query := "SELECT count(*) FROM core.submissions " + whereClause
	var total int
	if err := r.pool.QueryRow(ctx, query, arg).Scan(&total); err != nil {
		return 0, fmt.Errorf("подсчёт сабмитов: %w", err)
	}
	return total, nil
}

// passedPredicate — "зачтённый не пробный сабмит" литералом, а не
// параметром: только так планировщик доказывает совпадение с частичным
// индексом submissions_passed_user_task_idx (миграция 51) и в
// обобщённом плане подготовленного запроса.
const passedPredicate = `status = '` + string(submissionsdomain.StatusPassed) + `' AND NOT dry_run`

// ListDistinctPassedTaskIDsOf — см. application/port.
func (r *Repository) ListDistinctPassedTaskIDsOf(ctx context.Context, userIDs []int64) ([]int64, error) {
	const query = `
		SELECT DISTINCT task_id FROM core.submissions
		WHERE ` + passedPredicate + ` AND ($1::bigint[] IS NULL OR user_id = ANY($1))`
	rows, err := r.pool.Query(ctx, query, userIDs)
	if err != nil {
		return nil, fmt.Errorf("пройденные задачи участников лестницы: %w", err)
	}
	defer rows.Close()

	ids := []int64{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("чтение id пройденной задачи: %w", err)
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// DojoLadderPage — см. application/port. Участник лестницы — тот, у кого
// есть хотя бы один зачтённый не пробный сабмит ("не в рейтинге" = нет
// строки). Места — row_number по всей (суженной) лестнице, наружу уходят
// только верх и строка зрителя; число участников — count(*) OVER () той же
// выборки. Очки задач передаются массивами (unnest), а не JOIN'ом core.tasks:
// сложность задачи — знание tasks.
func (r *Repository) DojoLadderPage(ctx context.Context, userIDs []int64, taskPoints map[int64]int, viewerID int64, limit int) (submissionsport.DojoLadderPage, error) {
	page := submissionsport.DojoLadderPage{Items: []submissionsport.DojoLadderRow{}}
	ptIDs := make([]int64, 0, len(taskPoints))
	ptValues := make([]int32, 0, len(taskPoints))
	for id, p := range taskPoints {
		ptIDs = append(ptIDs, id)
		ptValues = append(ptValues, int32(p))
	}
	const query = `
		WITH points AS (
			SELECT task_id, points FROM unnest($1::bigint[], $2::int[]) AS p(task_id, points)
		), solved AS (
			SELECT DISTINCT user_id, task_id FROM core.submissions
			WHERE ` + passedPredicate + ` AND ($3::bigint[] IS NULL OR user_id = ANY($3))
		), ladder AS (
			SELECT s.user_id, COALESCE(sum(p.points), 0)::int AS points, count(*)::int AS solved
			FROM solved s LEFT JOIN points p ON p.task_id = s.task_id
			GROUP BY s.user_id
		), ranked AS (
			SELECT user_id, points, solved,
				row_number() OVER (ORDER BY points DESC, user_id ASC)::int AS place,
				count(*) OVER ()::int AS total
			FROM ladder
		)
		SELECT user_id, place, points, solved, total FROM ranked
		WHERE place <= $4 OR user_id = $5
		ORDER BY place`
	rows, err := r.pool.Query(ctx, query, ptIDs, ptValues, userIDs, limit, viewerID)
	if err != nil {
		return page, fmt.Errorf("лестница очков додзё: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var row submissionsport.DojoLadderRow
		if err := rows.Scan(&row.UserID, &row.Place, &row.Points, &row.Solved, &page.Total); err != nil {
			return page, fmt.Errorf("чтение строки лестницы очков додзё: %w", err)
		}
		if row.UserID == viewerID {
			me := row
			page.Me = &me
		}
		if row.Place <= limit {
			page.Items = append(page.Items, row)
		}
	}
	return page, rows.Err()
}

func (r *Repository) ListFirstPassedTaskIDsByUserBetween(ctx context.Context, from, to time.Time) (map[int64][]int64, error) {
	const query = `
		SELECT user_id, task_id FROM (
			SELECT user_id, task_id, min(created_at) AS first_passed
			FROM core.submissions
			WHERE status = $1 AND NOT dry_run
			GROUP BY user_id, task_id
		) t
		WHERE first_passed >= $2 AND first_passed < $3`
	rows, err := r.pool.Query(ctx, query, submissionsdomain.StatusPassed, from, to)
	if err != nil {
		return nil, fmt.Errorf("впервые пройденные задачи в окне: %w", err)
	}
	defer rows.Close()
	out := map[int64][]int64{}
	for rows.Next() {
		var userID, taskID int64
		if err := rows.Scan(&userID, &taskID); err != nil {
			return nil, fmt.Errorf("чтение пройденной задачи: %w", err)
		}
		out[userID] = append(out[userID], taskID)
	}
	return out, rows.Err()
}

func (r *Repository) ListFirstPassesBetween(ctx context.Context, from, to time.Time) ([]submissionsport.FirstPass, error) {
	const query = `
		SELECT user_id, task_id, first_passed FROM (
			SELECT user_id, task_id, min(created_at) AS first_passed
			FROM core.submissions
			WHERE status = $1 AND NOT dry_run
			GROUP BY user_id, task_id
		) t
		WHERE first_passed >= $2 AND first_passed < $3
		ORDER BY first_passed, user_id, task_id`
	rows, err := r.pool.Query(ctx, query, submissionsdomain.StatusPassed, from, to)
	if err != nil {
		return nil, fmt.Errorf("первые прохождения в окне: %w", err)
	}
	defer rows.Close()
	out := []submissionsport.FirstPass{}
	for rows.Next() {
		var fp submissionsport.FirstPass
		if err := rows.Scan(&fp.UserID, &fp.TaskID, &fp.At); err != nil {
			return nil, fmt.Errorf("чтение первого прохождения: %w", err)
		}
		out = append(out, fp)
	}
	return out, rows.Err()
}

func (r *Repository) ListPassedTaskIDsByUserAsOf(ctx context.Context, cutoff time.Time) (map[int64][]int64, error) {
	const query = `
		SELECT DISTINCT user_id, task_id FROM core.submissions
		WHERE status = $1 AND NOT dry_run AND created_at < $2`
	rows, err := r.pool.Query(ctx, query, submissionsdomain.StatusPassed, cutoff)
	if err != nil {
		return nil, fmt.Errorf("пройденные задачи всех пользователей на %s: %w", cutoff.Format(time.RFC3339), err)
	}
	defer rows.Close()
	out := map[int64][]int64{}
	for rows.Next() {
		var userID, taskID int64
		if err := rows.Scan(&userID, &taskID); err != nil {
			return nil, fmt.Errorf("чтение пройденной задачи: %w", err)
		}
		out[userID] = append(out[userID], taskID)
	}
	return out, rows.Err()
}

// ListAllDistinctPassedTaskIDs — какие РАЗНЫЕ задачи пользователь прошёл
// глобально, по всем курсам и вне курсов. Источник очков додзё для rank
// (через submissions.DojoPoints, который досчитывает очки по сложности
// каждой задачи: submissions не лезет в таблицу tasks напрямую, только
// через её порт).
func (r *Repository) ListAllDistinctPassedTaskIDs(ctx context.Context, userID int64) ([]int64, error) {
	const query = `
		SELECT DISTINCT task_id
		FROM core.submissions
		WHERE user_id = $1 AND status = $2 AND NOT dry_run`
	rows, err := r.pool.Query(ctx, query, userID, submissionsdomain.StatusPassed)
	if err != nil {
		return nil, fmt.Errorf("список пройденных задач пользователя %d: %w", userID, err)
	}
	defer rows.Close()

	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("чтение id пройденной задачи: %w", err)
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// ListPassedAmong — см. application/port.
func (r *Repository) ListPassedAmong(ctx context.Context, userID int64, taskIDs []int64) ([]int64, error) {
	if len(taskIDs) == 0 {
		return nil, nil
	}
	const query = `
		SELECT DISTINCT task_id
		FROM core.submissions
		WHERE user_id = $1 AND status = $2 AND NOT dry_run AND task_id = ANY($3)`
	rows, err := r.pool.Query(ctx, query, userID, submissionsdomain.StatusPassed, taskIDs)
	if err != nil {
		return nil, fmt.Errorf("пройденные задачи пользователя %d из набора: %w", userID, err)
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("чтение id пройденной задачи: %w", err)
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// CountDistinctPassedTasks — сколько РАЗНЫХ задач из taskIDs пользователь
// уже прошёл. Фильтрует только по своей же таблице (не JOIN'ит core.tasks) —
// список актуальных id задач курса submissions получает через tasks, Go-
// вызовом, а не SQL.
func (r *Repository) CountDistinctPassedTasks(ctx context.Context, userID int64, taskIDs []int64) (int, error) {
	if len(taskIDs) == 0 {
		return 0, nil
	}
	const query = `
		SELECT COUNT(DISTINCT task_id)
		FROM core.submissions
		WHERE user_id = $1 AND status = $2 AND NOT dry_run AND task_id = ANY($3)`
	var count int
	err := r.pool.QueryRow(ctx, query, userID, submissionsdomain.StatusPassed, taskIDs).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("подсчёт пройденных задач пользователя %d: %w", userID, err)
	}
	return count, nil
}

// FirstPassedSubmissionIDs — см. application/port. min(id), а не
// min(created_at): id монотонен и уникален, "первый" однозначен даже при
// одинаковом времени.
func (r *Repository) FirstPassedSubmissionIDs(ctx context.Context, userID int64, taskIDs []int64) (map[int64]int64, error) {
	result := make(map[int64]int64, len(taskIDs))
	if len(taskIDs) == 0 {
		return result, nil
	}
	const query = `
		SELECT task_id, min(id)
		FROM core.submissions
		WHERE user_id = $1 AND status = $2 AND NOT dry_run AND task_id = ANY($3)
		GROUP BY task_id`
	rows, err := r.pool.Query(ctx, query, userID, submissionsdomain.StatusPassed, taskIDs)
	if err != nil {
		return nil, fmt.Errorf("первые зачёты пользователя %d: %w", userID, err)
	}
	defer rows.Close()
	for rows.Next() {
		var taskID, id int64
		if err := rows.Scan(&taskID, &id); err != nil {
			return nil, fmt.Errorf("чтение первого зачёта: %w", err)
		}
		result[taskID] = id
	}
	return result, rows.Err()
}

// pendingReviewFilter — очередь ручной проверки: ждущие сабмиты по задачам
// ($2) от пользователей ($3). Литерал статуса и dry_run совпадают с
// предикатом частичного индекса submissions_manual_review_id_idx
// (миграция 52) — иначе планировщик его не возьмёт.
const pendingReviewFilter = `status = 'manual_review' AND NOT dry_run AND task_id = ANY($1) AND user_id = ANY($2)`

// ListPendingReview — страница сабмитов в статусе manual_review по набору
// задач от набора пользователей, от старых к новым (порядок очереди
// проверки, id ASC), и их общее число. Фильтр по участникам — в SQL, а не
// у вызывающего после загрузки очереди всего курса.
func (r *Repository) ListPendingReview(ctx context.Context, taskIDs, userIDs []int64, limit int, cursor int64) ([]submissionsport.PendingReview, int, error) {
	list := []submissionsport.PendingReview{}
	if len(taskIDs) == 0 || len(userIDs) == 0 {
		return list, 0, nil
	}
	total, err := r.CountPendingReview(ctx, taskIDs, userIDs)
	if err != nil {
		return nil, 0, err
	}
	const query = `
		SELECT id, task_id, user_id, created_at
		FROM core.submissions
		WHERE ` + pendingReviewFilter + ` AND id > $4
		ORDER BY id ASC
		LIMIT $3`
	rows, err := r.pool.Query(ctx, query, taskIDs, userIDs, limit, cursor)
	if err != nil {
		return nil, 0, fmt.Errorf("очередь ручной проверки: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var p submissionsport.PendingReview
		if err := rows.Scan(&p.SubmissionID, &p.TaskID, &p.UserID, &p.SubmittedAt); err != nil {
			return nil, 0, fmt.Errorf("чтение очереди ручной проверки: %w", err)
		}
		list = append(list, p)
	}
	return list, total, rows.Err()
}

// CountPendingReview — размер очереди ручной проверки (тот же фильтр).
func (r *Repository) CountPendingReview(ctx context.Context, taskIDs, userIDs []int64) (int, error) {
	if len(taskIDs) == 0 || len(userIDs) == 0 {
		return 0, nil
	}
	var n int
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM core.submissions WHERE `+pendingReviewFilter, taskIDs, userIDs).Scan(&n); err != nil {
		return 0, fmt.Errorf("размер очереди ручной проверки: %w", err)
	}
	return n, nil
}

// TaskStatsBatch — по набору задач: сколько разных пользователей решили
// (status=passed) и какой процент сабмитов проходит среди уже решённых
// судом (passed/failed, без pending/manual_review).
func (r *Repository) TaskStatsBatch(ctx context.Context, taskIDs []int64) (map[int64]submissionsport.TaskStats, error) {
	result := make(map[int64]submissionsport.TaskStats, len(taskIDs))
	if len(taskIDs) == 0 {
		return result, nil
	}
	const query = `
		SELECT task_id,
			COUNT(DISTINCT CASE WHEN status = $2 THEN user_id END) AS solved_count,
			COUNT(*) FILTER (WHERE status IN ($2, $3)) AS decided_count,
			COUNT(*) FILTER (WHERE status = $2) AS passed_count
		FROM core.submissions
		WHERE task_id = ANY($1) AND NOT dry_run
		GROUP BY task_id`
	rows, err := r.pool.Query(ctx, query, taskIDs, submissionsdomain.StatusPassed, submissionsdomain.StatusFailed)
	if err != nil {
		return nil, fmt.Errorf("статистика задач: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var taskID int64
		var solvedCount, decidedCount, passedCount int
		if err := rows.Scan(&taskID, &solvedCount, &decidedCount, &passedCount); err != nil {
			return nil, fmt.Errorf("чтение статистики задачи: %w", err)
		}
		stats := submissionsport.TaskStats{SolvedCount: solvedCount}
		if decidedCount > 0 {
			stats.SuccessRatePct = passedCount * 100 / decidedCount
		}
		result[taskID] = stats
	}
	return result, rows.Err()
}

// PageBySuccessRate — см. порт. Процент — та же формула, что в
// TaskStatsBatch (целочисленно, passed*100/decided, без решённых исходов —
// 0), задачи без сабмитов получают -1 и уходят в конец.
func (r *Repository) PageBySuccessRate(ctx context.Context, taskIDs []int64, offset, limit int) ([]int64, error) {
	if len(taskIDs) == 0 || offset >= len(taskIDs) {
		return []int64{}, nil
	}
	const query = `
		WITH ids AS (
			SELECT id, ord FROM unnest($1::bigint[]) WITH ORDINALITY AS u(id, ord)
		), st AS (
			SELECT task_id,
				COUNT(*) FILTER (WHERE status IN ($2, $3)) AS decided_count,
				COUNT(*) FILTER (WHERE status = $2) AS passed_count
			FROM core.submissions
			WHERE task_id = ANY($1) AND NOT dry_run
			GROUP BY task_id
		)
		SELECT ids.id
		FROM ids LEFT JOIN st ON st.task_id = ids.id
		ORDER BY CASE
			WHEN st.task_id IS NULL THEN -1
			WHEN st.decided_count = 0 THEN 0
			ELSE st.passed_count * 100 / st.decided_count
		END DESC, ids.ord
		OFFSET $4 LIMIT $5`
	rows, err := r.pool.Query(ctx, query, taskIDs, submissionsdomain.StatusPassed, submissionsdomain.StatusFailed, offset, limit)
	if err != nil {
		return nil, fmt.Errorf("порядок задач по проценту сдач: %w", err)
	}
	defer rows.Close()

	page := make([]int64, 0, limit)
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("чтение id задачи: %w", err)
		}
		page = append(page, id)
	}
	return page, rows.Err()
}

// PageBySolvers — см. порт. Решившие — разные пользователи с зачтённым не
// пробным сабмитом, та же формула, что у TaskStatsBatch.solved_count;
// задачи без решивших — 0, внутри равных — исходный порядок.
func (r *Repository) PageBySolvers(ctx context.Context, taskIDs []int64, offset, limit int) ([]int64, error) {
	if len(taskIDs) == 0 || offset >= len(taskIDs) {
		return []int64{}, nil
	}
	const query = `
		WITH ids AS (
			SELECT id, ord FROM unnest($1::bigint[]) WITH ORDINALITY AS u(id, ord)
		), st AS (
			SELECT task_id, COUNT(DISTINCT user_id) AS solvers
			FROM core.submissions
			WHERE task_id = ANY($1) AND status = $2 AND NOT dry_run
			GROUP BY task_id
		)
		SELECT ids.id
		FROM ids LEFT JOIN st ON st.task_id = ids.id
		ORDER BY COALESCE(st.solvers, 0) DESC, ids.ord
		OFFSET $3 LIMIT $4`
	rows, err := r.pool.Query(ctx, query, taskIDs, submissionsdomain.StatusPassed, offset, limit)
	if err != nil {
		return nil, fmt.Errorf("порядок задач по числу решивших: %w", err)
	}
	defer rows.Close()

	page := make([]int64, 0, limit)
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("чтение id задачи: %w", err)
		}
		page = append(page, id)
	}
	return page, rows.Err()
}

// ViewerTaskSets — см. порт. Правило то же, что у ViewerStatesBatch:
// решена — есть зачтённый не пробный сабмит, начата — не пробные сабмиты
// есть, зачтённого нет.
func (r *Repository) ViewerTaskSets(ctx context.Context, userID int64) (solved, attempted []int64, err error) {
	const query = `
		SELECT task_id, bool_or(status = $2) AS solved
		FROM core.submissions
		WHERE user_id = $1 AND NOT dry_run
		GROUP BY task_id`
	rows, err := r.pool.Query(ctx, query, userID, submissionsdomain.StatusPassed)
	if err != nil {
		return nil, nil, fmt.Errorf("решённые и начатые задачи пользователя %d: %w", userID, err)
	}
	defer rows.Close()

	solved, attempted = []int64{}, []int64{}
	for rows.Next() {
		var taskID int64
		var ok bool
		if err := rows.Scan(&taskID, &ok); err != nil {
			return nil, nil, fmt.Errorf("чтение состояния задачи: %w", err)
		}
		if ok {
			solved = append(solved, taskID)
		} else {
			attempted = append(attempted, taskID)
		}
	}
	return solved, attempted, rows.Err()
}

// ViewerStatesBatch — "solved"/"attempted" по задачам, где у пользователя
// есть хоть один сабмит.
func (r *Repository) ViewerStatesBatch(ctx context.Context, userID int64, taskIDs []int64) (map[int64]string, error) {
	result := make(map[int64]string, len(taskIDs))
	if len(taskIDs) == 0 {
		return result, nil
	}
	const query = `
		SELECT task_id, bool_or(status = $3) AS solved
		FROM core.submissions
		WHERE user_id = $1 AND task_id = ANY($2) AND NOT dry_run
		GROUP BY task_id`
	rows, err := r.pool.Query(ctx, query, userID, taskIDs, submissionsdomain.StatusPassed)
	if err != nil {
		return nil, fmt.Errorf("состояния задач пользователя %d: %w", userID, err)
	}
	defer rows.Close()

	for rows.Next() {
		var taskID int64
		var solved bool
		if err := rows.Scan(&taskID, &solved); err != nil {
			return nil, fmt.Errorf("чтение состояния задачи: %w", err)
		}
		if solved {
			result[taskID] = "solved"
		} else {
			result[taskID] = "attempted"
		}
	}
	return result, rows.Err()
}

// LatestDuelProgress — лучший счёт участника среди всех его сдач, привязанных
// к дуэли: MAX по агрегату на сабмит, не последний сабмит — иначе неудачная
// попытка после хорошей откатила бы полосу прогресса соперника назад (см.
// Волна 2, Блок 1, package doc в application/port).
func (r *Repository) LatestDuelProgress(ctx context.Context, duelID, userID int64) (passed, total int, found bool, err error) {
	const query = `
		SELECT MAX(passed), MAX(total)
		FROM (
			SELECT COUNT(*) FILTER (WHERE r.passed) AS passed, COUNT(*) AS total
			FROM core.submissions s
			JOIN core.submission_test_results r ON r.submission_id = s.id
			WHERE s.duel_id = $1 AND s.user_id = $2
			GROUP BY s.id
		) t`
	var maxPassed, maxTotal *int
	if err := r.pool.QueryRow(ctx, query, duelID, userID).Scan(&maxPassed, &maxTotal); err != nil {
		return 0, 0, false, fmt.Errorf("счёт тестов пользователя %d в дуэли %d: %w", userID, duelID, err)
	}
	if maxPassed == nil {
		return 0, 0, false, nil
	}
	return *maxPassed, *maxTotal, true, nil
}

// LatestControlRun — исход самого свежего ЗАВЕРШЁННОГО контрольного прогона
// задачи заданного вида, сделанного после since (см. Волна 2, Блок 4).
// Незавершённый прогон (pending) не считается ни прошедшим, ни упавшим —
// иначе "пустая попытка должна упасть" сходилась бы ещё до выполнения.
// since — момент последнего изменения задачи/тест-кейсов: прогоны старого
// чекера новый не проверяют. found=false — подходящего прогона нет.
func (r *Repository) LatestControlRun(ctx context.Context, taskID int64, kind submissionsdomain.ControlRunKind, since time.Time) (passed, found bool, err error) {
	const query = `
		SELECT status = $3
		FROM core.submissions
		WHERE task_id = $1 AND control_run_kind = $2
		  AND status IN ($3, $4) AND created_at > $5
		ORDER BY created_at DESC, id DESC
		LIMIT 1`
	err = r.pool.QueryRow(ctx, query, taskID, string(kind), submissionsdomain.StatusPassed, submissionsdomain.StatusFailed, since).Scan(&passed)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, false, nil
	}
	if err != nil {
		return false, false, fmt.Errorf("последний контрольный прогон задачи %d (%s): %w", taskID, kind, err)
	}
	return passed, true, nil
}

// SaveTestResults пишет результаты по тестам/проверкам сабмита. Вызывается
// в той же транзакции, что и Save самого сабмита (см. application/command) —
// сабмит без результатов или результаты без сабмита не должны пережить
// сбой на полпути.
func (r *Repository) SaveTestResults(ctx context.Context, q db.Querier, submissionID int64, results []submissionsdomain.TestResult) error {
	if len(results) == 0 {
		return nil
	}
	const query = `
		INSERT INTO core.submission_test_results
			(submission_id, test_case_id, name, passed, duration_ms, output, position)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`
	for i, res := range results {
		if _, err := q.Exec(ctx, query, submissionID, res.TestCaseID, res.Name, res.Passed, res.DurationMS, res.Output, i+1); err != nil {
			return fmt.Errorf("сохранение результата теста %q сабмита %d: %w", res.Name, submissionID, err)
		}
	}
	return nil
}

func (r *Repository) ListTestResults(ctx context.Context, submissionID int64) ([]submissionsdomain.TestResult, error) {
	const query = `
		SELECT test_case_id, name, passed, duration_ms, output
		FROM core.submission_test_results
		WHERE submission_id = $1
		ORDER BY position`
	rows, err := r.pool.Query(ctx, query, submissionID)
	if err != nil {
		return nil, fmt.Errorf("результаты тестов сабмита %d: %w", submissionID, err)
	}
	defer rows.Close()
	return scanTestResults(rows)
}

// ListTestResultsBySubmissionIDs — батчем для списков сабмитов (история,
// очередь проверки, детектор StuckOn) — без N+1 на каждый сабмит списка.
func (r *Repository) ListTestResultsBySubmissionIDs(ctx context.Context, submissionIDs []int64) (map[int64][]submissionsdomain.TestResult, error) {
	out := make(map[int64][]submissionsdomain.TestResult)
	if len(submissionIDs) == 0 {
		return out, nil
	}
	const query = `
		SELECT submission_id, test_case_id, name, passed, duration_ms, output
		FROM core.submission_test_results
		WHERE submission_id = ANY($1)
		ORDER BY submission_id, position`
	rows, err := r.pool.Query(ctx, query, submissionIDs)
	if err != nil {
		return nil, fmt.Errorf("результаты тестов сабмитов: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var submissionID int64
		var res submissionsdomain.TestResult
		if err := rows.Scan(&submissionID, &res.TestCaseID, &res.Name, &res.Passed, &res.DurationMS, &res.Output); err != nil {
			return nil, fmt.Errorf("чтение результата теста: %w", err)
		}
		out[submissionID] = append(out[submissionID], res)
	}
	return out, rows.Err()
}

func scanTestResults(rows pgx.Rows) ([]submissionsdomain.TestResult, error) {
	var list []submissionsdomain.TestResult
	for rows.Next() {
		var res submissionsdomain.TestResult
		if err := rows.Scan(&res.TestCaseID, &res.Name, &res.Passed, &res.DurationMS, &res.Output); err != nil {
			return nil, fmt.Errorf("чтение результата теста: %w", err)
		}
		list = append(list, res)
	}
	return list, rows.Err()
}

// StuckOn ищет тест/проверку, проваленную во всех последних
// submissionsdomain.StuckStreak сабмитах задачи подряд в пределах 7 дней —
// то, что короче, отсекает окно первым (7 дней даёт меньше сабмитов, чем
// StuckStreak — значит серии ещё нет). Сабмиты вообще без единого
// результата теста (ошибка компиляции, таймаут окружения) исключаются из
// окна целиком — они не в счёт, "валится всё" не то же самое, что
// "застрял на одном тесте".
func (r *Repository) StuckOn(ctx context.Context, userID, taskID int64) (*submissionsdomain.StuckTest, error) {
	const windowQuery = `
		SELECT s.id
		FROM core.submissions s
		WHERE s.user_id = $1 AND s.task_id = $2 AND NOT s.dry_run
		  AND s.created_at >= now() - interval '7 days'
		  AND EXISTS (SELECT 1 FROM core.submission_test_results r WHERE r.submission_id = s.id)
		ORDER BY s.created_at DESC
		LIMIT $3`
	rows, err := r.pool.Query(ctx, windowQuery, userID, taskID, submissionsdomain.StuckStreak)
	if err != nil {
		return nil, fmt.Errorf("окно сабмитов для детектора застревания (task=%d, user=%d): %w", taskID, userID, err)
	}
	var submissionIDs []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, fmt.Errorf("чтение id сабмита: %w", err)
		}
		submissionIDs = append(submissionIDs, id)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()

	if len(submissionIDs) < submissionsdomain.StuckStreak {
		return nil, nil
	}

	results, err := r.ListTestResultsBySubmissionIDs(ctx, submissionIDs)
	if err != nil {
		return nil, err
	}

	type tally struct {
		name      string
		seen      int
		allFailed bool
	}
	byKey := make(map[string]*tally)
	for _, submissionID := range submissionIDs {
		for _, res := range results[submissionID] {
			// Ключ — test_case_id, если он есть (code_judge, стабилен даже
			// при переименовании), иначе имя (ssh_sandbox, там нет строки
			// test_case вообще).
			key := res.Name
			if res.TestCaseID != nil {
				key = fmt.Sprintf("tc:%d", *res.TestCaseID)
			}
			t, ok := byKey[key]
			if !ok {
				t = &tally{name: res.Name, allFailed: true}
				byKey[key] = t
			}
			t.seen++
			if res.Passed {
				t.allFailed = false
			}
		}
	}
	for _, t := range byKey {
		if t.seen == len(submissionIDs) && t.allFailed {
			return &submissionsdomain.StuckTest{Name: t.name, Attempts: t.seen}, nil
		}
	}
	return nil, nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func (r *Repository) scanOne(row rowScanner) (*submissionsdomain.Submission, error) {
	var id, taskID, userID int64
	var status string
	var code, output *string
	var gradedBy *int64
	var gradeComment *string
	var duelID *int64
	var dryRun bool
	var controlRunKind *string
	var createdAt, updatedAt time.Time
	var languageID *int
	err := row.Scan(&id, &taskID, &userID, &status, &code, &output, &gradedBy, &gradeComment, &duelID, &dryRun, &controlRunKind, &createdAt, &updatedAt, &languageID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("чтение сабмита: %w", err)
	}
	var kind *submissionsdomain.ControlRunKind
	if controlRunKind != nil {
		k := submissionsdomain.ControlRunKind(*controlRunKind)
		kind = &k
	}
	return submissionsdomain.Hydrate(id, taskID, userID, submissionsdomain.Status(status), code, output, gradedBy, gradeComment, duelID, dryRun, kind, languageID, createdAt, updatedAt), nil
}

func (r *Repository) list(ctx context.Context, query string, args ...any) ([]*submissionsdomain.Submission, error) {
	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("список сабмитов: %w", err)
	}
	defer rows.Close()

	var list []*submissionsdomain.Submission
	for rows.Next() {
		s, err := r.scanOne(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, s)
	}
	return list, rows.Err()
}

func (r *Repository) ProgressCells(ctx context.Context, userIDs, taskIDs []int64) ([]submissionsport.ProgressCell, error) {
	cells := make([]submissionsport.ProgressCell, 0)
	if len(userIDs) == 0 || len(taskIDs) == 0 {
		return cells, nil
	}
	const query = `
		WITH s AS (
			SELECT user_id, task_id, status, created_at
			FROM core.submissions
			WHERE NOT dry_run AND user_id = ANY($1) AND task_id = ANY($2)
		), passed AS (
			SELECT user_id, task_id, min(created_at) AS first_passed_at
			FROM s WHERE status = $3
			GROUP BY user_id, task_id
		)
		SELECT s.user_id, s.task_id,
			count(*),
			count(*) FILTER (WHERE p.first_passed_at IS NOT NULL AND s.created_at <= p.first_passed_at),
			min(s.created_at), max(s.created_at), p.first_passed_at,
			bool_or(s.status = $4)
		FROM s LEFT JOIN passed p ON p.user_id = s.user_id AND p.task_id = s.task_id
		GROUP BY s.user_id, s.task_id, p.first_passed_at`
	rows, err := r.pool.Query(ctx, query, userIDs, taskIDs, submissionsdomain.StatusPassed, submissionsdomain.StatusManualReview)
	if err != nil {
		return nil, fmt.Errorf("ячейки журнала: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var c submissionsport.ProgressCell
		if err := rows.Scan(&c.UserID, &c.TaskID, &c.Attempts, &c.AttemptsToPass, &c.FirstAttemptAt, &c.LastAttemptAt, &c.FirstPassedAt, &c.InReview); err != nil {
			return nil, fmt.Errorf("чтение ячейки журнала: %w", err)
		}
		cells = append(cells, c)
	}
	return cells, rows.Err()
}
