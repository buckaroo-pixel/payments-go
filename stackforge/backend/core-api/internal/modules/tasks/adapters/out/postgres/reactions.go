package postgres

import (
	"context"
	"fmt"

	tasksdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/tasks/domain"
)

// SetReaction — итоговое состояние оценки, а не переключатель: upsert по
// первичному ключу (пользователь, задача) или удаление строки. Повтор того
// же запроса ничего не меняет, два одновременных не создают двух строк.
func (r *Repository) SetReaction(ctx context.Context, taskID, userID int64, reaction tasksdomain.Reaction) error {
	if reaction == tasksdomain.ReactionNone {
		if _, err := r.pool.Exec(ctx, `DELETE FROM core.task_reactions WHERE user_id = $1 AND task_id = $2`, userID, taskID); err != nil {
			return fmt.Errorf("снятие оценки задачи %d: %w", taskID, err)
		}
		return nil
	}
	const query = `
		INSERT INTO core.task_reactions (user_id, task_id, value)
		VALUES ($1, $2, $3)
		ON CONFLICT (user_id, task_id) DO UPDATE
		SET value = EXCLUDED.value, updated_at = now()
		WHERE core.task_reactions.value <> EXCLUDED.value`
	if _, err := r.pool.Exec(ctx, query, userID, taskID, string(reaction)); err != nil {
		return fmt.Errorf("оценка задачи %d: %w", taskID, err)
	}
	return nil
}

// ReactionSummary — число «нравится» и собственная оценка userID; число «не
// нравится» не считается вовсе — его не показывают.
func (r *Repository) ReactionSummary(ctx context.Context, taskID, userID int64) (tasksdomain.ReactionSummary, error) {
	const query = `
		SELECT
			count(*) FILTER (WHERE value = 'like'),
			COALESCE(max(value) FILTER (WHERE user_id = $2), '')
		FROM core.task_reactions
		WHERE task_id = $1`
	var likes int
	var mine string
	if err := r.pool.QueryRow(ctx, query, taskID, userID).Scan(&likes, &mine); err != nil {
		return tasksdomain.ReactionSummary{}, fmt.Errorf("оценки задачи %d: %w", taskID, err)
	}
	return tasksdomain.ReactionSummary{LikeCount: likes, Mine: tasksdomain.Reaction(mine)}, nil
}

// Similar — похожие задачи: та же ветка (тип), видимые зрителю
// (verifiedOnly — только проверенные; excludeCourseIDs — черновики курсов),
// без самой задачи; кандидат — общий тег или тир рядом (разница уровней ≤
// tierWindow, см. tasksdomain.TierLevel). Порядок: больше общих тегов,
// ближе по тиру, раньше заведена.
func (r *Repository) Similar(ctx context.Context, taskID int64, verifiedOnly bool, excludeCourseIDs []int64, tierWindow, limit int) ([]*tasksdomain.Task, error) {
	if excludeCourseIDs == nil {
		excludeCourseIDs = []int64{}
	}
	const query = `
		WITH me AS (
			SELECT id, type, COALESCE(10 - kyu_tier, 9 + dan_tier) AS lvl FROM core.tasks WHERE id = $1
		), cand AS (
			SELECT t.id,
				(SELECT count(*) FROM core.task_tags tt
				 WHERE tt.task_id = t.id AND tt.tag_id IN (SELECT tag_id FROM core.task_tags WHERE task_id = $1)) AS overlap,
				abs(COALESCE(10 - t.kyu_tier, 9 + t.dan_tier) - me.lvl) AS dist
			FROM core.tasks t, me
			WHERE t.type = me.type AND t.id <> me.id
			  AND (NOT $2 OR t.verified_at IS NOT NULL)
			  AND (t.course_id IS NULL OR t.course_id <> ALL($3))
		)
		SELECT t.id, t.course_id, t.type, t.lesson_id, t.slug, t.title, t.description, t.difficulty, t.language_id, t.cpu_time_limit, t.check_mode, t.checker_script, t.diagnostic_script, t.sandbox_ttl_minutes, t.kyu_tier, t.dan_tier, t.verified_at, t.created_at, t.updated_at
		FROM cand JOIN core.tasks t ON t.id = cand.id
		WHERE cand.overlap > 0 OR cand.dist <= $4
		ORDER BY cand.overlap DESC, cand.dist ASC NULLS LAST, t.id
		LIMIT $5`
	rows, err := r.pool.Query(ctx, query, taskID, verifiedOnly, excludeCourseIDs, tierWindow, limit)
	if err != nil {
		return nil, fmt.Errorf("похожие задачи %d: %w", taskID, err)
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
