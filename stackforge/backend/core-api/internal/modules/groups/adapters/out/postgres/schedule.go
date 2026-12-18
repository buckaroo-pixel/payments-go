package postgres

import (
	"context"
	"fmt"
	"time"

	groupsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/groups/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
)

// Расписание потока (core.group_lesson_schedule): даты открытия и срока уроков.

func scanSchedule(rows interface {
	Next() bool
	Scan(...any) error
	Err() error
}) ([]groupsdomain.ScheduleEntry, error) {
	entries := make([]groupsdomain.ScheduleEntry, 0)
	for rows.Next() {
		var e groupsdomain.ScheduleEntry
		var opens, due *time.Time
		if err := rows.Scan(&e.LessonID, &opens, &due); err != nil {
			return nil, fmt.Errorf("чтение расписания: %w", err)
		}
		e.OpensAt, e.DueAt = opens, due
		entries = append(entries, e)
	}
	return entries, rows.Err()
}

func (r *Repository) ListSchedule(ctx context.Context, groupID int64) ([]groupsdomain.ScheduleEntry, error) {
	rows, err := r.pool.Query(ctx, `SELECT lesson_id, opens_at, due_at FROM core.group_lesson_schedule WHERE group_id = $1 ORDER BY lesson_id`, groupID)
	if err != nil {
		return nil, fmt.Errorf("расписание потока %d: %w", groupID, err)
	}
	defer rows.Close()
	return scanSchedule(rows)
}

func (r *Repository) ReplaceSchedule(ctx context.Context, q db.Querier, groupID int64, entries []groupsdomain.ScheduleEntry) error {
	if _, err := q.Exec(ctx, `DELETE FROM core.group_lesson_schedule WHERE group_id = $1`, groupID); err != nil {
		return fmt.Errorf("очистка расписания потока %d: %w", groupID, err)
	}
	for _, e := range entries {
		if _, err := q.Exec(ctx, `INSERT INTO core.group_lesson_schedule (group_id, lesson_id, opens_at, due_at) VALUES ($1, $2, $3, $4)`,
			groupID, e.LessonID, e.OpensAt, e.DueAt); err != nil {
			return fmt.Errorf("расписание урока %d потока %d: %w", e.LessonID, groupID, err)
		}
	}
	return nil
}

func (r *Repository) ListScheduleForUser(ctx context.Context, userID, courseID int64) ([]groupsdomain.ScheduleEntry, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT s.lesson_id, s.opens_at, s.due_at
		FROM core.group_lesson_schedule s
		WHERE s.group_id = (
			SELECT g.id FROM core.groups g
			JOIN core.group_members m ON m.group_id = g.id
			WHERE m.user_id = $1 AND g.course_id = $2
			ORDER BY m.added_at DESC, g.id DESC
			LIMIT 1)
		ORDER BY s.lesson_id`, userID, courseID)
	if err != nil {
		return nil, fmt.Errorf("расписание студента %d по курсу %d: %w", userID, courseID, err)
	}
	defer rows.Close()
	return scanSchedule(rows)
}
