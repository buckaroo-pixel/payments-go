package postgres

import (
	"context"
	"fmt"

	submissionsport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/submissions/application/port"
	submissionsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/submissions/domain"
)

// ListStuckPairs — правило StuckOn целиком в SQL и сразу для всех пар:
// окно — последние StuckStreak сабмитов пары за 7 дней (только сабмиты хотя
// бы с одним результатом теста); пара застряла, если окно полное и в нём
// есть тест (ключ — test_case_id, иначе имя, как в StuckOn), который
// встречается в каждом результате окна и ни разу не пройден.
func (r *Repository) ListStuckPairs(ctx context.Context, userIDs, taskIDs []int64) ([]submissionsport.StuckPair, error) {
	pairs := []submissionsport.StuckPair{}
	if len(userIDs) == 0 || len(taskIDs) == 0 {
		return pairs, nil
	}
	const query = `
		WITH win AS (
			SELECT s.id, s.user_id, s.task_id,
				row_number() OVER (PARTITION BY s.user_id, s.task_id ORDER BY s.created_at DESC, s.id DESC) AS rn
			FROM core.submissions s
			WHERE s.user_id = ANY($1) AND s.task_id = ANY($2) AND NOT s.dry_run
			  AND s.created_at >= now() - interval '7 days'
			  AND EXISTS (SELECT 1 FROM core.submission_test_results r WHERE r.submission_id = s.id)
		),
		last AS (
			SELECT id, user_id, task_id FROM win WHERE rn <= $3
		),
		full_window AS (
			SELECT user_id, task_id FROM last GROUP BY user_id, task_id HAVING count(*) = $3
		),
		stuck_tests AS (
			SELECT l.user_id, l.task_id
			FROM last l
			JOIN full_window f ON f.user_id = l.user_id AND f.task_id = l.task_id
			JOIN core.submission_test_results r ON r.submission_id = l.id
			GROUP BY l.user_id, l.task_id,
				CASE WHEN r.test_case_id IS NOT NULL THEN 'tc:' || r.test_case_id::text ELSE r.name END
			HAVING count(*) = $3 AND NOT bool_or(r.passed)
		)
		SELECT DISTINCT user_id, task_id FROM stuck_tests`
	rows, err := r.pool.Query(ctx, query, userIDs, taskIDs, submissionsdomain.StuckStreak)
	if err != nil {
		return nil, fmt.Errorf("детектор застревания по набору пар: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var p submissionsport.StuckPair
		if err := rows.Scan(&p.UserID, &p.TaskID); err != nil {
			return nil, fmt.Errorf("чтение застрявшей пары: %w", err)
		}
		pairs = append(pairs, p)
	}
	return pairs, rows.Err()
}

// ListLowSuccessRateTasks — процент сдач (passed среди passed+failed, без
// пробных) у каждой задачи хотя бы с одним решением, медиана по kyu-тиру
// (средняя пара — среднее двух, с отбрасыванием дробной части, как
// целочисленное деление), и задачи ниже ratio × медианы. Тир — из
// core.tasks: витринная агрегация читает соседнюю таблицу только ради него.
func (r *Repository) ListLowSuccessRateTasks(ctx context.Context, minSample int, ratio float64, limit int) ([]submissionsport.LowSuccessTask, int, error) {
	const query = `
		WITH st AS (
			SELECT s.task_id, t.kyu_tier,
				(count(*) FILTER (WHERE s.status = $1)) * 100
					/ count(*) FILTER (WHERE s.status IN ($1, $2)) AS rate
			FROM core.submissions s
			JOIN core.tasks t ON t.id = s.task_id
			WHERE NOT s.dry_run AND t.kyu_tier IS NOT NULL
			GROUP BY s.task_id, t.kyu_tier
			HAVING count(*) FILTER (WHERE s.status = $1) > 0
		),
		ranked AS (
			SELECT kyu_tier, rate,
				row_number() OVER (PARTITION BY kyu_tier ORDER BY rate) AS rn,
				count(*) OVER (PARTITION BY kyu_tier) AS n
			FROM st
		),
		med AS (
			SELECT kyu_tier,
				(max(rate) FILTER (WHERE rn = (n + 1) / 2) + max(rate) FILTER (WHERE rn = (n + 2) / 2)) / 2 AS median
			FROM ranked
			GROUP BY kyu_tier
			HAVING max(n) >= $3
		)
		SELECT st.task_id, st.kyu_tier, st.rate, med.median, count(*) OVER () AS total
		FROM st
		JOIN med ON med.kyu_tier = st.kyu_tier
		WHERE med.median > 0 AND st.rate::float8 < med.median::float8 * $4
		ORDER BY st.task_id
		LIMIT $5`
	rows, err := r.pool.Query(ctx, query, submissionsdomain.StatusPassed, submissionsdomain.StatusFailed, minSample, ratio, limit)
	if err != nil {
		return nil, 0, fmt.Errorf("задачи с низким процентом сдач: %w", err)
	}
	defer rows.Close()

	list := []submissionsport.LowSuccessTask{}
	total := 0
	for rows.Next() {
		var t submissionsport.LowSuccessTask
		if err := rows.Scan(&t.TaskID, &t.KyuTier, &t.SuccessRatePct, &t.MedianPct, &total); err != nil {
			return nil, 0, fmt.Errorf("чтение задачи с низким процентом сдач: %w", err)
		}
		list = append(list, t)
	}
	return list, total, rows.Err()
}
