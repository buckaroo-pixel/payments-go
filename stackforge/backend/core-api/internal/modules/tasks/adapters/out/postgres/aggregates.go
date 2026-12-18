package postgres

import (
	"context"
	"fmt"

	tasksport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/tasks/application/port"
	tasksdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/tasks/domain"
)

// Агрегаты для составных экранов (обзор мастерской, «Курсы», прогресс по
// ветке): одним запросом на весь каталог, без выгрузки полных строк задач.

// CountAll — сколько задач в каталоге всего (курсовые и миссии).
func (r *Repository) CountAll(ctx context.Context) (int, error) {
	var n int
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM core.tasks`).Scan(&n); err != nil {
		return 0, fmt.Errorf("подсчёт задач каталога: %w", err)
	}
	return n, nil
}

// ListUnverified — задачи, которые требуют проверки (code_judge или
// ssh_sandbox с check_mode=auto, см. tasksdomain.Task.RequiresVerification),
// но ещё не проверены; по возрастанию id, не больше limit. Второе значение —
// сколько таких задач всего, без учёта limit.
func (r *Repository) ListUnverified(ctx context.Context, limit int) ([]tasksport.UnverifiedTask, int, error) {
	const query = `
		SELECT t.id, t.title,
			t.type = $1 AND NOT EXISTS (SELECT 1 FROM core.test_cases tc WHERE tc.task_id = t.id) AS no_test_cases,
			count(*) OVER () AS total
		FROM core.tasks t
		WHERE (t.type = $1 OR t.check_mode = $2) AND t.verified_at IS NULL
		ORDER BY t.id
		LIMIT $3`
	rows, err := r.pool.Query(ctx, query, tasksdomain.TypeCodeJudge, tasksdomain.CheckModeAuto, limit)
	if err != nil {
		return nil, 0, fmt.Errorf("непроверенные задачи: %w", err)
	}
	defer rows.Close()

	list := []tasksport.UnverifiedTask{}
	total := 0
	for rows.Next() {
		var t tasksport.UnverifiedTask
		if err := rows.Scan(&t.ID, &t.Title, &t.NoTestCases, &total); err != nil {
			return nil, 0, fmt.Errorf("чтение непроверенной задачи: %w", err)
		}
		list = append(list, t)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	// Страница пуста (limit меньше единицы невозможен, значит задач нет
	// вовсе) — total остаётся нулём и так.
	return list, total, nil
}

// CountTiers — число задач каталога по (тип, kyu_tier, dan_tier, решена ли
// пользователем): решённые — те, чей id в solvedIDs. Строк — десятки, а не
// по одной на задачу; правило «по уровню» к ним применяет вызывающая
// сторона (rankdomain.Available), здесь его нет.
func (r *Repository) CountTiers(ctx context.Context, solvedIDs []int64) ([]tasksport.TierCount, error) {
	if solvedIDs == nil {
		solvedIDs = []int64{}
	}
	const query = `
		SELECT type, kyu_tier, dan_tier, id = ANY($1) AS solved, count(*)
		FROM core.tasks
		GROUP BY 1, 2, 3, 4`
	rows, err := r.pool.Query(ctx, query, solvedIDs)
	if err != nil {
		return nil, fmt.Errorf("задачи по тирам: %w", err)
	}
	defer rows.Close()

	list := []tasksport.TierCount{}
	for rows.Next() {
		var c tasksport.TierCount
		var taskType string
		if err := rows.Scan(&taskType, &c.KyuTier, &c.DanTier, &c.Solved, &c.Count); err != nil {
			return nil, fmt.Errorf("чтение задач по тирам: %w", err)
		}
		c.Type = tasksdomain.Type(taskType)
		list = append(list, c)
	}
	return list, rows.Err()
}

// CountByCourses — число задач каждого курса из набора; курса без задач в
// карте нет.
func (r *Repository) CountByCourses(ctx context.Context, courseIDs []int64) (map[int64]int, error) {
	result := make(map[int64]int, len(courseIDs))
	if len(courseIDs) == 0 {
		return result, nil
	}
	rows, err := r.pool.Query(ctx, `SELECT course_id, count(*) FROM core.tasks WHERE course_id = ANY($1) GROUP BY course_id`, courseIDs)
	if err != nil {
		return nil, fmt.Errorf("подсчёт задач курсов: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var courseID int64
		var n int
		if err := rows.Scan(&courseID, &n); err != nil {
			return nil, fmt.Errorf("чтение числа задач курса: %w", err)
		}
		result[courseID] = n
	}
	return result, rows.Err()
}

// CountManualByCourse — см. application/port.
func (r *Repository) CountManualByCourse(ctx context.Context, courseID int64) (int, error) {
	var n int
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM core.tasks WHERE course_id = $1 AND check_mode = 'manual'`, courseID).Scan(&n); err != nil {
		return 0, fmt.Errorf("задачи курса %d с ручной проверкой: %w", courseID, err)
	}
	return n, nil
}

// ListIDsByCourses — id задач каждого курса из набора (в порядке создания,
// как у ListTasksByCourse); курса без задач в карте нет.
func (r *Repository) ListIDsByCourses(ctx context.Context, courseIDs []int64) (map[int64][]int64, error) {
	result := make(map[int64][]int64, len(courseIDs))
	if len(courseIDs) == 0 {
		return result, nil
	}
	rows, err := r.pool.Query(ctx, `SELECT course_id, id FROM core.tasks WHERE course_id = ANY($1) ORDER BY created_at, id`, courseIDs)
	if err != nil {
		return nil, fmt.Errorf("id задач курсов: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var courseID, id int64
		if err := rows.Scan(&courseID, &id); err != nil {
			return nil, fmt.Errorf("чтение id задачи курса: %w", err)
		}
		result[courseID] = append(result[courseID], id)
	}
	return result, rows.Err()
}
