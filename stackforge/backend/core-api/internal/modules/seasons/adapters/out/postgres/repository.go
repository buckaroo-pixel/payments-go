// Package postgres — реализация seasonsport.Repository.
package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	seasonsport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/seasons/application/port"
	seasonsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/seasons/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
)

type Repository struct{ pool *pgxpool.Pool }

func NewRepository(pool *pgxpool.Pool) *Repository { return &Repository{pool: pool} }

var _ seasonsport.Repository = (*Repository)(nil)

func (r *Repository) LatestPeriod(ctx context.Context) (seasonsdomain.Period, bool, error) {
	var p time.Time
	err := r.pool.QueryRow(ctx, `SELECT period FROM core.seasons ORDER BY period DESC LIMIT 1`).Scan(&p)
	if errors.Is(err, pgx.ErrNoRows) {
		return seasonsdomain.Period{}, false, nil
	}
	if err != nil {
		return seasonsdomain.Period{}, false, fmt.Errorf("последний сезон: %w", err)
	}
	return seasonsdomain.PeriodOf(p), true, nil
}

func (r *Repository) EnsureSeason(ctx context.Context, p seasonsdomain.Period) error {
	if _, err := r.pool.Exec(ctx, `INSERT INTO core.seasons (period) VALUES ($1) ON CONFLICT (period) DO NOTHING`, p.Time()); err != nil {
		return fmt.Errorf("заведение сезона %s: %w", p.Time().Format("2006-01"), err)
	}
	return nil
}

func scanSeasons(rows pgx.Rows) ([]seasonsdomain.Season, error) {
	defer rows.Close()
	out := []seasonsdomain.Season{}
	for rows.Next() {
		var s seasonsdomain.Season
		var period time.Time
		if err := rows.Scan(&s.ID, &period, &s.ClosedAt, &s.WinnerID); err != nil {
			return nil, fmt.Errorf("чтение сезона: %w", err)
		}
		s.Period = seasonsdomain.PeriodOf(period)
		out = append(out, s)
	}
	return out, rows.Err()
}

func (r *Repository) ListOpenBefore(ctx context.Context, p seasonsdomain.Period) ([]seasonsdomain.Season, error) {
	rows, err := r.pool.Query(ctx, `SELECT id, period, closed_at, winner_id FROM core.seasons WHERE closed_at IS NULL AND period < $1 ORDER BY period`, p.Time())
	if err != nil {
		return nil, fmt.Errorf("открытые сезоны: %w", err)
	}
	return scanSeasons(rows)
}

func (r *Repository) ListClosed(ctx context.Context, limit int) ([]seasonsdomain.Season, error) {
	rows, err := r.pool.Query(ctx, `SELECT id, period, closed_at, winner_id FROM core.seasons WHERE closed_at IS NOT NULL ORDER BY period DESC LIMIT $1`, limit)
	if err != nil {
		return nil, fmt.Errorf("закрытые сезоны: %w", err)
	}
	return scanSeasons(rows)
}

func (r *Repository) CloseSeason(ctx context.Context, q db.Querier, seasonID int64, closedAt time.Time, winnerID *int64, standings []seasonsdomain.Standing) (bool, error) {
	tag, err := q.Exec(ctx, `UPDATE core.seasons SET closed_at = $2, winner_id = $3 WHERE id = $1 AND closed_at IS NULL`, seasonID, closedAt, winnerID)
	if err != nil {
		return false, fmt.Errorf("закрытие сезона %d: %w", seasonID, err)
	}
	if tag.RowsAffected() == 0 {
		return false, nil
	}
	for _, st := range standings {
		if _, err := q.Exec(ctx, `INSERT INTO core.season_standings (season_id, user_id, place, points, solved) VALUES ($1,$2,$3,$4,$5)`,
			seasonID, st.UserID, st.Place, st.Points, st.Solved); err != nil {
			return false, fmt.Errorf("итоги сезона %d: %w", seasonID, err)
		}
	}
	return true, nil
}

func (r *Repository) TopStandings(ctx context.Context, seasonID int64, limit int) ([]seasonsdomain.Standing, error) {
	rows, err := r.pool.Query(ctx, `SELECT user_id, place, points, solved FROM core.season_standings WHERE season_id = $1 ORDER BY place LIMIT $2`, seasonID, limit)
	if err != nil {
		return nil, fmt.Errorf("итоги сезона %d: %w", seasonID, err)
	}
	defer rows.Close()
	out := []seasonsdomain.Standing{}
	for rows.Next() {
		var st seasonsdomain.Standing
		if err := rows.Scan(&st.UserID, &st.Place, &st.Points, &st.Solved); err != nil {
			return nil, fmt.Errorf("чтение итогов: %w", err)
		}
		out = append(out, st)
	}
	return out, rows.Err()
}

func (r *Repository) ViewerStandings(ctx context.Context, userID int64, seasonIDs []int64) (map[int64]seasonsdomain.Standing, error) {
	out := map[int64]seasonsdomain.Standing{}
	if len(seasonIDs) == 0 {
		return out, nil
	}
	rows, err := r.pool.Query(ctx, `SELECT season_id, user_id, place, points, solved FROM core.season_standings WHERE user_id = $1 AND season_id = ANY($2)`, userID, seasonIDs)
	if err != nil {
		return nil, fmt.Errorf("места пользователя %d в сезонах: %w", userID, err)
	}
	defer rows.Close()
	for rows.Next() {
		var seasonID int64
		var st seasonsdomain.Standing
		if err := rows.Scan(&seasonID, &st.UserID, &st.Place, &st.Points, &st.Solved); err != nil {
			return nil, fmt.Errorf("чтение места в сезоне: %w", err)
		}
		out[seasonID] = st
	}
	return out, rows.Err()
}

func (r *Repository) BestStanding(ctx context.Context, userID int64) (seasonsdomain.Period, int, bool, error) {
	var period time.Time
	var place int
	err := r.pool.QueryRow(ctx, `
		SELECT s.period, st.place
		FROM core.season_standings st
		JOIN core.seasons s ON s.id = st.season_id
		WHERE st.user_id = $1 AND s.closed_at IS NOT NULL
		ORDER BY st.place, s.period DESC
		LIMIT 1`, userID).Scan(&period, &place)
	if errors.Is(err, pgx.ErrNoRows) {
		return seasonsdomain.Period{}, 0, false, nil
	}
	if err != nil {
		return seasonsdomain.Period{}, 0, false, fmt.Errorf("лучшее место пользователя %d: %w", userID, err)
	}
	return seasonsdomain.PeriodOf(period), place, true, nil
}

func (r *Repository) HasSnapshot(ctx context.Context, ladder seasonsdomain.Ladder, week time.Time) (bool, error) {
	var ok bool
	if err := r.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM core.ladder_snapshots WHERE ladder = $1 AND week_start = $2)`, string(ladder), week).Scan(&ok); err != nil {
		return false, fmt.Errorf("проверка недельного снимка (%s): %w", ladder, err)
	}
	return ok, nil
}

func (r *Repository) SaveSnapshot(ctx context.Context, q db.Querier, ladder seasonsdomain.Ladder, week time.Time, standings []seasonsdomain.Standing) error {
	for _, st := range standings {
		if _, err := q.Exec(ctx, `INSERT INTO core.ladder_snapshots (ladder, week_start, user_id, place, points) VALUES ($1,$2,$3,$4,$5) ON CONFLICT DO NOTHING`,
			string(ladder), week, st.UserID, st.Place, st.Points); err != nil {
			return fmt.Errorf("недельный снимок (%s): %w", ladder, err)
		}
	}
	return nil
}

func (r *Repository) SnapshotPlaces(ctx context.Context, ladder seasonsdomain.Ladder, week time.Time) (map[int64]int, error) {
	rows, err := r.pool.Query(ctx, `SELECT user_id, place FROM core.ladder_snapshots WHERE ladder = $1 AND week_start = $2`, string(ladder), week)
	if err != nil {
		return nil, fmt.Errorf("места недельного снимка (%s): %w", ladder, err)
	}
	defer rows.Close()
	out := map[int64]int{}
	for rows.Next() {
		var uid int64
		var place int
		if err := rows.Scan(&uid, &place); err != nil {
			return nil, fmt.Errorf("чтение снимка: %w", err)
		}
		out[uid] = place
	}
	return out, rows.Err()
}
