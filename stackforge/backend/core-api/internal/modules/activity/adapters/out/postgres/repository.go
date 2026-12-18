// Package postgres — реализация activityport.Repository поверх Postgres.
package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	activityport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/activity/application/port"
	activitydomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/activity/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
)

type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

var _ activityport.Repository = (*Repository)(nil)

// Save — Entry только создаётся, никогда не обновляется (проекция
// append-only, см. package doc в domain). Строка с уже записанным ключом
// дедупликации пропускается (ON CONFLICT DO NOTHING — не ошибка): это и
// есть повторная доставка того же факта.
func (r *Repository) Save(ctx context.Context, q db.Querier, e *activitydomain.Entry) (bool, error) {
	const query = `
		INSERT INTO core.activity (user_id, kind, title, gain, dedup_key)
		VALUES ($1, $2, $3, $4, NULLIF($5, ''))
		ON CONFLICT (user_id, dedup_key) WHERE dedup_key IS NOT NULL DO NOTHING
		RETURNING id, occurred_at`
	var id int64
	var occurredAt time.Time
	err := q.QueryRow(ctx, query, e.UserID(), string(e.Kind()), e.Title(), e.Gain(), e.DedupKey()).Scan(&id, &occurredAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("запись активности (user=%d, kind=%s): %w", e.UserID(), e.Kind(), err)
	}
	e.MarkPersisted(id, occurredAt)
	return true, nil
}

// ListByUser — keyset (cursor), не OFFSET — та же причина, что и у
// submissions.ListByUser: лента активного пользователя растёт вместе с
// использованием платформы.
func (r *Repository) ListByUser(ctx context.Context, userID int64, limit int, cursor int64) ([]*activitydomain.Entry, int, error) {
	const countQuery = `SELECT count(*) FROM core.activity WHERE user_id = $1`
	var total int
	if err := r.pool.QueryRow(ctx, countQuery, userID).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("подсчёт активности пользователя %d: %w", userID, err)
	}

	const query = `
		SELECT id, user_id, kind, title, gain, occurred_at
		FROM core.activity
		WHERE user_id = $1 AND ($3 = 0 OR id < $3)
		ORDER BY id DESC
		LIMIT $2`
	rows, err := r.pool.Query(ctx, query, userID, limit, cursor)
	if err != nil {
		return nil, 0, fmt.Errorf("лента активности пользователя %d: %w", userID, err)
	}
	defer rows.Close()

	var list []*activitydomain.Entry
	for rows.Next() {
		e, err := scanEntry(rows)
		if err != nil {
			return nil, 0, err
		}
		list = append(list, e)
	}
	return list, total, rows.Err()
}

// ListByUserDay — события одного дня UTC; границы [day, day+1) по occurred_at.
func (r *Repository) ListByUserDay(ctx context.Context, userID int64, day time.Time, limit int, cursor int64) ([]*activitydomain.Entry, int, error) {
	from := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, time.UTC)
	until := from.AddDate(0, 0, 1)

	var total int
	if err := r.pool.QueryRow(ctx,
		`SELECT count(*) FROM core.activity WHERE user_id = $1 AND occurred_at >= $2 AND occurred_at < $3`,
		userID, from, until).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("подсчёт активности пользователя %d за день: %w", userID, err)
	}

	rows, err := r.pool.Query(ctx, `
		SELECT id, user_id, kind, title, gain, occurred_at
		FROM core.activity
		WHERE user_id = $1 AND occurred_at >= $3 AND occurred_at < $4 AND ($5 = 0 OR id < $5)
		ORDER BY id DESC
		LIMIT $2`, userID, limit, from, until, cursor)
	if err != nil {
		return nil, 0, fmt.Errorf("активность пользователя %d за день: %w", userID, err)
	}
	defer rows.Close()

	list := make([]*activitydomain.Entry, 0)
	for rows.Next() {
		e, err := scanEntry(rows)
		if err != nil {
			return nil, 0, err
		}
		list = append(list, e)
	}
	return list, total, rows.Err()
}

// ListActiveDates — календарные даты (полночь UTC-нормализованные через
// date_trunc на стороне БД, не в Go — часовой пояс сервера один на всех),
// в которые у пользователя было хотя бы одно событие с occurred_at >= since.
func (r *Repository) ListActiveDates(ctx context.Context, userID int64, since time.Time) ([]time.Time, error) {
	const query = `
		SELECT DISTINCT date_trunc('day', occurred_at)
		FROM core.activity
		WHERE user_id = $1 AND occurred_at >= $2`
	rows, err := r.pool.Query(ctx, query, userID, since)
	if err != nil {
		return nil, fmt.Errorf("активные дни пользователя %d: %w", userID, err)
	}
	defer rows.Close()

	var dates []time.Time
	for rows.Next() {
		var d time.Time
		if err := rows.Scan(&d); err != nil {
			return nil, fmt.Errorf("чтение активного дня: %w", err)
		}
		dates = append(dates, d)
	}
	return dates, rows.Err()
}

func (r *Repository) CountByDay(ctx context.Context, userID int64, from, until time.Time) (map[string]int, error) {
	const query = `
		SELECT to_char((occurred_at AT TIME ZONE 'UTC')::date, 'YYYY-MM-DD'), count(*)
		FROM core.activity
		WHERE user_id = $1 AND occurred_at >= $2 AND occurred_at < $3
		GROUP BY 1`
	rows, err := r.pool.Query(ctx, query, userID, from, until)
	if err != nil {
		return nil, fmt.Errorf("события пользователя %d по дням: %w", userID, err)
	}
	defer rows.Close()
	counts := make(map[string]int)
	for rows.Next() {
		var day string
		var n int
		if err := rows.Scan(&day, &n); err != nil {
			return nil, fmt.Errorf("чтение числа событий за день: %w", err)
		}
		counts[day] = n
	}
	return counts, rows.Err()
}

func scanEntry(row interface {
	Scan(dest ...any) error
}) (*activitydomain.Entry, error) {
	var id, userID int64
	var kind, title, gain string
	var occurredAt time.Time
	if err := row.Scan(&id, &userID, &kind, &title, &gain, &occurredAt); err != nil {
		return nil, fmt.Errorf("чтение записи активности: %w", err)
	}
	return activitydomain.Hydrate(id, userID, activitydomain.Kind(kind), title, gain, occurredAt), nil
}

// RankSnapshot — см. package doc в application/port.
func (r *Repository) RankSnapshot(ctx context.Context, userID int64) (points int, kyu, dan *int, found bool, err error) {
	const query = `SELECT dojo_points, kyu, dan FROM core.activity_rank_snapshot WHERE user_id = $1`
	err = r.pool.QueryRow(ctx, query, userID).Scan(&points, &kyu, &dan)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil, nil, false, nil
	}
	if err != nil {
		return 0, nil, nil, false, fmt.Errorf("снимок ранга пользователя %d: %w", userID, err)
	}
	return points, kyu, dan, true, nil
}

func (r *Repository) SaveRankSnapshot(ctx context.Context, q db.Querier, userID int64, points int, kyu, dan *int) error {
	const query = `
		INSERT INTO core.activity_rank_snapshot (user_id, dojo_points, kyu, dan, updated_at)
		VALUES ($1, $2, $3, $4, now())
		ON CONFLICT (user_id) DO UPDATE SET dojo_points = $2, kyu = $3, dan = $4, updated_at = now()`
	if _, err := q.Exec(ctx, query, userID, points, kyu, dan); err != nil {
		return fmt.Errorf("сохранение снимка ранга пользователя %d: %w", userID, err)
	}
	return nil
}
