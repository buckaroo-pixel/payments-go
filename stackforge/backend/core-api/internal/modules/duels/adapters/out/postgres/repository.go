// Package postgres — реализация duelsport.Repository поверх Postgres.
package postgres

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	duelsport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/duels/application/port"
	duelsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/duels/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
)

type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

var _ duelsport.Repository = (*Repository)(nil)

// Save сохраняет агрегат целиком: без id — вставляет новую строку, иначе
// обновляет существующую. q — обычный *pgxpool.Pool вне транзакции или
// pgx.Tx, когда создание дуэли должно закоммититься вместе с записью в
// outbox (см. application/command, Challenge) — остальные переходы события
// не публикуют и передают q напрямую.
func (r *Repository) Save(ctx context.Context, q db.Querier, d *duelsdomain.Duel) error {
	if d.ID() == 0 {
		const query = `
			INSERT INTO core.duels (task_id, challenger_id, opponent_id, mode, status, rematch_of_id)
			VALUES ($1, $2, $3, $4, $5, $6)
			ON CONFLICT DO NOTHING
			RETURNING id, created_at`
		var id int64
		var createdAt time.Time
		err := q.QueryRow(ctx, query, d.TaskID(), d.ChallengerID(), d.OpponentID(), string(d.Mode()), string(d.Status()), d.RematchOfID()).
			Scan(&id, &createdAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return duelsport.ErrPendingExists
		}
		if err != nil {
			return fmt.Errorf("создание дуэли: %w", err)
		}
		d.MarkPersisted(id, createdAt)
		return nil
	}

	// Все переходы через Save — из pending (принять, отклонить, отменить,
	// истечь): условие в WHERE делает их атомарными — принять и отклонить
	// одновременно, или отменить уже принятый вызов, не выйдет.
	const query = `
		UPDATE core.duels
		SET status = $2, winner_id = $3, started_at = $4, finished_at = $5, finish_reason = $6
		WHERE id = $1 AND status = 'pending'`
	var finishReason any
	if d.FinishReason() != nil {
		finishReason = string(*d.FinishReason())
	}
	tag, err := q.Exec(ctx, query, d.ID(), string(d.Status()), d.WinnerID(), d.StartedAt(), d.FinishedAt(), finishReason)
	if err != nil {
		return fmt.Errorf("обновление дуэли %d: %w", d.ID(), err)
	}
	if tag.RowsAffected() == 0 {
		return duelsport.ErrNotPending
	}
	return nil
}

func (r *Repository) FindPending(ctx context.Context, challengerID, opponentID, taskID int64) (*duelsdomain.Duel, error) {
	const query = `
		SELECT id, task_id, challenger_id, opponent_id, mode, status, winner_id, created_at, started_at, finished_at, rematch_of_id, finish_reason
		FROM core.duels
		WHERE challenger_id = $1 AND opponent_id = $2 AND task_id = $3 AND status = 'pending'`
	return r.scan(r.pool.QueryRow(ctx, query, challengerID, opponentID, taskID))
}

func (r *Repository) FindRematchBySource(ctx context.Context, duelID int64) (*duelsdomain.Duel, error) {
	const query = `
		SELECT id, task_id, challenger_id, opponent_id, mode, status, winner_id, created_at, started_at, finished_at, rematch_of_id, finish_reason
		FROM core.duels WHERE rematch_of_id = $1`
	return r.scan(r.pool.QueryRow(ctx, query, duelID))
}

func (r *Repository) ExpireStalePending(ctx context.Context, q db.Querier, challengerID, opponentID, taskID int64, cutoff time.Time) error {
	const query = `
		UPDATE core.duels SET status = 'expired', finished_at = now()
		WHERE challenger_id = $1 AND opponent_id = $2 AND task_id = $3 AND status = 'pending' AND created_at < $4`
	if _, err := q.Exec(ctx, query, challengerID, opponentID, taskID, cutoff); err != nil {
		return fmt.Errorf("погашение просроченных вызовов: %w", err)
	}
	return nil
}

// duelRatingLockSpace — первый ключ двухключевой advisory-блокировки
// рейтинга (второй — id пользователя): своё пространство, чтобы не
// пересечься с другими advisory-блокировками базы.
const duelRatingLockSpace = 17017

func (r *Repository) LockRatings(ctx context.Context, q db.Querier, userIDs ...int64) (map[int64]int, error) {
	ids := slices.Clone(userIDs)
	slices.Sort(ids)
	ids = slices.Compact(ids)
	for _, id := range ids {
		if _, err := q.Exec(ctx, `SELECT pg_advisory_xact_lock($1, $2)`, duelRatingLockSpace, int32(id)); err != nil {
			return nil, fmt.Errorf("блокировка рейтинга пользователя %d: %w", id, err)
		}
	}
	rows, err := q.Query(ctx, `SELECT user_id, rating FROM core.duel_ratings WHERE user_id = ANY($1)`, ids)
	if err != nil {
		return nil, fmt.Errorf("рейтинги участников: %w", err)
	}
	defer rows.Close()
	out := make(map[int64]int, len(ids))
	for rows.Next() {
		var id int64
		var rating int
		if err := rows.Scan(&id, &rating); err != nil {
			return nil, fmt.Errorf("чтение рейтинга: %w", err)
		}
		out[id] = rating
	}
	return out, rows.Err()
}

func (r *Repository) FindByID(ctx context.Context, id int64) (*duelsdomain.Duel, error) {
	const query = `
		SELECT id, task_id, challenger_id, opponent_id, mode, status, winner_id, created_at, started_at, finished_at, rematch_of_id, finish_reason
		FROM core.duels
		WHERE id = $1`
	return r.scan(r.pool.QueryRow(ctx, query, id))
}

func (r *Repository) SetPresence(ctx context.Context, duelID, userID int64, present bool) error {
	const query = `
		INSERT INTO core.duel_presence (duel_id, user_id, present, last_seen_at)
		VALUES ($1, $2, $3, now())
		ON CONFLICT (duel_id, user_id) DO UPDATE
		SET present = EXCLUDED.present, last_seen_at = now()`
	if _, err := r.pool.Exec(ctx, query, duelID, userID, present); err != nil {
		return fmt.Errorf("heartbeat участника %d дуэли %d: %w", userID, duelID, err)
	}
	return nil
}

func (r *Repository) Presence(ctx context.Context, duelID int64) (map[int64]duelsport.Presence, error) {
	rows, err := r.pool.Query(ctx, `SELECT user_id, present, last_seen_at FROM core.duel_presence WHERE duel_id = $1`, duelID)
	if err != nil {
		return nil, fmt.Errorf("присутствие в дуэли %d: %w", duelID, err)
	}
	defer rows.Close()
	result := make(map[int64]duelsport.Presence, 2)
	for rows.Next() {
		var userID int64
		var p duelsport.Presence
		if err := rows.Scan(&userID, &p.Present, &p.LastSeenAt); err != nil {
			return nil, fmt.Errorf("чтение присутствия: %w", err)
		}
		result[userID] = p
	}
	return result, rows.Err()
}

// FindActiveByParticipantAndTask — есть ли у пользователя активная дуэль по
// этой задаче; вызывается на каждый Graded-сабмит (см. application/command,
// HandleGradedSubmission) и на каждую сдачу решения (см. submissions,
// ActiveDuelFinder), поэтому важен индекс duels_active_task_idx (см.
// миграцию), а не полный скан. started_at > cutoff — статус остаётся
// 'active' сколь угодно долго, если истёкшую дуэль никто не открыл (см.
// duelsquery.expireIfNeeded, ленивое разрешение); без фильтра по сроку
// сдача месяц спустя получила бы duel_id мёртвого поединка.
func (r *Repository) FindActiveByParticipantAndTask(ctx context.Context, userID, taskID int64) (*duelsdomain.Duel, error) {
	const query = `
		SELECT id, task_id, challenger_id, opponent_id, mode, status, winner_id, created_at, started_at, finished_at, rematch_of_id, finish_reason
		FROM core.duels
		WHERE task_id = $1 AND status = 'active' AND started_at <= $3 AND started_at > $4
		  AND (challenger_id = $2 OR opponent_id = $2)
		LIMIT 1`
	now := time.Now()
	cutoff := now.Add(-duelsdomain.RaceExpiry)
	return r.scan(r.pool.QueryRow(ctx, query, taskID, userID, now, cutoff))
}

// ListByParticipant — приглашения, активные дуэли и история пользователя.
// Keyset (cursor), не OFFSET — по той же причине, что submissions.ListByUser:
// история дуэлей одного активного пользователя растёт вместе с
// использованием платформы, OFFSET деградировал бы линейно.
func (r *Repository) ListByParticipant(ctx context.Context, userID int64, limit int, cursor int64) ([]*duelsdomain.Duel, int, error) {
	total, err := r.count(ctx, userID)
	if err != nil {
		return nil, 0, err
	}

	const query = `
		SELECT id, task_id, challenger_id, opponent_id, mode, status, winner_id, created_at, started_at, finished_at, rematch_of_id, finish_reason
		FROM core.duels
		WHERE (challenger_id = $1 OR opponent_id = $1) AND ($3 = 0 OR id < $3)
		ORDER BY id DESC
		LIMIT $2`

	rows, err := r.pool.Query(ctx, query, userID, limit, cursor)
	if err != nil {
		return nil, 0, fmt.Errorf("список дуэлей пользователя %d: %w", userID, err)
	}
	defer rows.Close()

	var list []*duelsdomain.Duel
	for rows.Next() {
		d, err := r.scan(rows)
		if err != nil {
			return nil, 0, err
		}
		list = append(list, d)
	}
	return list, total, rows.Err()
}

func (r *Repository) count(ctx context.Context, userID int64) (int, error) {
	const query = `SELECT count(*) FROM core.duels WHERE challenger_id = $1 OR opponent_id = $1`
	var total int
	if err := r.pool.QueryRow(ctx, query, userID).Scan(&total); err != nil {
		return 0, fmt.Errorf("подсчёт дуэлей пользователя %d: %w", userID, err)
	}
	return total, nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func (r *Repository) scan(row rowScanner) (*duelsdomain.Duel, error) {
	var id, taskID, challengerID, opponentID int64
	var mode, status string
	var winnerID *int64
	var createdAt time.Time
	var startedAt, finishedAt *time.Time
	var rematchOfID *int64
	var finishReasonRaw *string
	err := row.Scan(&id, &taskID, &challengerID, &opponentID, &mode, &status, &winnerID, &createdAt, &startedAt, &finishedAt, &rematchOfID, &finishReasonRaw)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("чтение дуэли: %w", err)
	}
	var finishReason *duelsdomain.FinishReason
	if finishReasonRaw != nil {
		reason := duelsdomain.FinishReason(*finishReasonRaw)
		finishReason = &reason
	}
	return duelsdomain.Hydrate(id, taskID, challengerID, opponentID, duelsdomain.Mode(mode), duelsdomain.Status(status), winnerID, createdAt, startedAt, finishedAt, rematchOfID, finishReason), nil
}

// --- Duel rating (Эло) ---

// FindRating — nil, если у пользователя ещё не было рейтинговых дуэлей;
// стартовое значение (1000) в этом случае возвращает application (Rating/
// ratingOrDefault), не записывая строку впрок для каждого зарегистрированного
// пользователя.
func (r *Repository) FindRating(ctx context.Context, userID int64) (*int, error) {
	const query = `SELECT rating FROM core.duel_ratings WHERE user_id = $1`
	var rating int
	err := r.pool.QueryRow(ctx, query, userID).Scan(&rating)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("рейтинг дуэлей пользователя %d: %w", userID, err)
	}
	return &rating, nil
}

// ListRatings — см. package doc в application/port. userIDs nil — вся
// таблица; иначе фильтр ANY($1).
func (r *Repository) ListRatings(ctx context.Context, userIDs []int64) ([]duelsport.RatingEntry, error) {
	const query = `
		SELECT user_id, rating FROM core.duel_ratings
		WHERE ($1::bigint[] IS NULL OR user_id = ANY($1))
		ORDER BY rating DESC, user_id ASC`
	rows, err := r.pool.Query(ctx, query, userIDs)
	if err != nil {
		return nil, fmt.Errorf("список рейтингов дуэлей: %w", err)
	}
	defer rows.Close()

	var list []duelsport.RatingEntry
	for rows.Next() {
		var e duelsport.RatingEntry
		if err := rows.Scan(&e.UserID, &e.Rating); err != nil {
			return nil, fmt.Errorf("чтение рейтинга дуэлей: %w", err)
		}
		list = append(list, e)
	}
	return list, rows.Err()
}

// RatingsPage — см. application/port. Места — row_number по всей (суженной)
// лестнице, наружу уходят только верх и строка зрителя; число участников —
// count(*) OVER () той же выборки.
func (r *Repository) RatingsPage(ctx context.Context, userIDs []int64, viewerID int64, limit int) (duelsport.RatingsPage, error) {
	page := duelsport.RatingsPage{Items: []duelsport.RankedRating{}}
	const query = `
		SELECT user_id, rating, place, total FROM (
			SELECT user_id, rating,
				row_number() OVER (ORDER BY rating DESC, user_id ASC)::int AS place,
				count(*) OVER ()::int AS total
			FROM core.duel_ratings
			WHERE ($1::bigint[] IS NULL OR user_id = ANY($1))
		) ranked
		WHERE place <= $2 OR user_id = $3
		ORDER BY place`
	rows, err := r.pool.Query(ctx, query, userIDs, limit, viewerID)
	if err != nil {
		return page, fmt.Errorf("лестница Эло: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var e duelsport.RankedRating
		if err := rows.Scan(&e.UserID, &e.Rating, &e.Place, &page.Total); err != nil {
			return page, fmt.Errorf("чтение строки лестницы Эло: %w", err)
		}
		if e.UserID == viewerID {
			me := e
			page.Me = &me
		}
		if e.Place <= limit {
			page.Items = append(page.Items, e)
		}
	}
	return page, rows.Err()
}

// RatingsAsOf — см. package doc в application/port. Обе стороны дуэли
// разворачиваются в строки (участник, рейтинг после, момент), берётся
// последняя строка каждого участника строго раньше cutoff.
func (r *Repository) RatingsAsOf(ctx context.Context, cutoff time.Time) ([]duelsport.RatingEntry, error) {
	const query = `
		SELECT DISTINCT ON (user_id) user_id, rating FROM (
			SELECT challenger_id AS user_id, challenger_rating_after AS rating, finished_at, id
			FROM core.duels
			WHERE mode = 'ranked' AND challenger_rating_after IS NOT NULL AND finished_at < $1
			UNION ALL
			SELECT opponent_id, opponent_rating_after, finished_at, id
			FROM core.duels
			WHERE mode = 'ranked' AND opponent_rating_after IS NOT NULL AND finished_at < $1
		) r
		ORDER BY user_id, finished_at DESC, id DESC`
	rows, err := r.pool.Query(ctx, query, cutoff)
	if err != nil {
		return nil, fmt.Errorf("рейтинги дуэлей на момент: %w", err)
	}
	defer rows.Close()
	list := []duelsport.RatingEntry{}
	for rows.Next() {
		var e duelsport.RatingEntry
		if err := rows.Scan(&e.UserID, &e.Rating); err != nil {
			return nil, fmt.Errorf("чтение рейтинга на момент: %w", err)
		}
		list = append(list, e)
	}
	return list, rows.Err()
}

// WinsLossesBatch — победы одним запросом (winner_id = ANY), поражения —
// участие минус победы (второй запрос, объединяющий обе стороны дуэли) —
// проще, чем один запрос с CASE по обеим колонкам сразу, и читается яснее.
func (r *Repository) WinsLossesBatch(ctx context.Context, userIDs []int64) (map[int64]duelsport.WinsLosses, error) {
	result := make(map[int64]duelsport.WinsLosses, len(userIDs))
	if len(userIDs) == 0 {
		return result, nil
	}

	const winsQuery = `
		SELECT winner_id, count(*) FROM core.duels
		WHERE status = 'finished' AND mode = 'ranked' AND winner_id = ANY($1)
		GROUP BY winner_id`
	winsRows, err := r.pool.Query(ctx, winsQuery, userIDs)
	if err != nil {
		return nil, fmt.Errorf("подсчёт побед: %w", err)
	}
	wins := make(map[int64]int, len(userIDs))
	for winsRows.Next() {
		var userID int64
		var count int
		if err := winsRows.Scan(&userID, &count); err != nil {
			winsRows.Close()
			return nil, fmt.Errorf("чтение побед: %w", err)
		}
		wins[userID] = count
	}
	winsRows.Close()
	if err := winsRows.Err(); err != nil {
		return nil, err
	}

	const participationsQuery = `
		SELECT user_id, count(*) FROM (
			SELECT challenger_id AS user_id FROM core.duels WHERE status = 'finished' AND mode = 'ranked'
			UNION ALL
			SELECT opponent_id AS user_id FROM core.duels WHERE status = 'finished' AND mode = 'ranked'
		) p
		WHERE user_id = ANY($1)
		GROUP BY user_id`
	partRows, err := r.pool.Query(ctx, participationsQuery, userIDs)
	if err != nil {
		return nil, fmt.Errorf("подсчёт сыгранных рейтинговых дуэлей: %w", err)
	}
	defer partRows.Close()
	for partRows.Next() {
		var userID int64
		var total int
		if err := partRows.Scan(&userID, &total); err != nil {
			return nil, fmt.Errorf("чтение сыгранных дуэлей: %w", err)
		}
		w := wins[userID]
		result[userID] = duelsport.WinsLosses{Wins: w, Losses: total - w}
	}
	return result, partRows.Err()
}

// ResolveActiveDuel — см. package doc в application/port. CAS в WHERE —
// status = 'active' — единственная защита от двойного применения: если
// строка не найдена/не обновлена (кто-то успел раньше), ok=false без
// единого побочного эффекта — рейтинг в этом случае даже не пытаемся
// записать. q — та же внешняя транзакция, что и у Save (см. package doc
// там же): вызывающая сторона (application/command или application/query)
// сама оборачивает это в tx.WithinTx вместе с публикацией duels.Finished
// (см. Волна 2, Блок 5) — раньше эта функция открывала транзакцию сама, но
// тогда некуда было бы атомарно приложить публикацию события.
func (r *Repository) ResolveActiveDuel(ctx context.Context, q db.Querier, duelID, challengerID, opponentID int64, newStatus duelsdomain.Status, outcome duelsport.ResolveOutcome) (bool, error) {
	const updQuery = `
		UPDATE core.duels
		SET status = $2, winner_id = $3, finished_at = $4,
			challenger_rating_before = $5, challenger_rating_after = $6,
			opponent_rating_before = $7, opponent_rating_after = $8, finish_reason = $9
		WHERE id = $1 AND status = 'active'`
	var finishReason any
	if outcome.FinishReason != nil {
		finishReason = string(*outcome.FinishReason)
	}
	tag, err := q.Exec(ctx, updQuery, duelID, string(newStatus), outcome.WinnerID, outcome.FinishedAt,
		outcome.ChallengerRatingBefore, outcome.ChallengerRatingAfter, outcome.OpponentRatingBefore, outcome.OpponentRatingAfter, finishReason)
	if err != nil {
		return false, fmt.Errorf("разрешение дуэли %d: %w", duelID, err)
	}
	if tag.RowsAffected() == 0 {
		return false, nil
	}

	if outcome.WinnerID != nil && outcome.ChallengerRatingAfter != nil {
		var winnerRating, loserRating int
		var loserID int64
		if *outcome.WinnerID == challengerID {
			winnerRating, loserRating, loserID = *outcome.ChallengerRatingAfter, *outcome.OpponentRatingAfter, opponentID
		} else {
			winnerRating, loserRating, loserID = *outcome.OpponentRatingAfter, *outcome.ChallengerRatingAfter, challengerID
		}
		const ratingQuery = `
			INSERT INTO core.duel_ratings (user_id, rating, updated_at)
			VALUES ($1, $2, now())
			ON CONFLICT (user_id) DO UPDATE SET rating = $2, updated_at = now()`
		if _, err := q.Exec(ctx, ratingQuery, *outcome.WinnerID, winnerRating); err != nil {
			return false, fmt.Errorf("запись рейтинга победителя %d: %w", *outcome.WinnerID, err)
		}
		if _, err := q.Exec(ctx, ratingQuery, loserID, loserRating); err != nil {
			return false, fmt.Errorf("запись рейтинга проигравшего %d: %w", loserID, err)
		}
	}

	return true, nil
}

// FindRatingSnapshot — см. package doc в application/port.
func (r *Repository) FindRatingSnapshot(ctx context.Context, duelID int64) (chBefore, chAfter, opBefore, opAfter *int, err error) {
	const query = `
		SELECT challenger_rating_before, challenger_rating_after, opponent_rating_before, opponent_rating_after
		FROM core.duels WHERE id = $1`
	err = r.pool.QueryRow(ctx, query, duelID).Scan(&chBefore, &chAfter, &opBefore, &opAfter)
	if err != nil {
		return nil, nil, nil, nil, fmt.Errorf("снимок рейтинга дуэли %d: %w", duelID, err)
	}
	return chBefore, chAfter, opBefore, opAfter, nil
}

func (r *Repository) RatingDeltas(ctx context.Context, duelIDs []int64, userID int64) (map[int64]int, error) {
	result := make(map[int64]int, len(duelIDs))
	if len(duelIDs) == 0 {
		return result, nil
	}
	const query = `
		SELECT id,
			CASE WHEN challenger_id = $2
				THEN challenger_rating_after - challenger_rating_before
				ELSE opponent_rating_after - opponent_rating_before
			END
		FROM core.duels
		WHERE id = ANY($1) AND (challenger_id = $2 OR opponent_id = $2)
			AND challenger_rating_before IS NOT NULL AND challenger_rating_after IS NOT NULL
			AND opponent_rating_before IS NOT NULL AND opponent_rating_after IS NOT NULL`
	rows, err := r.pool.Query(ctx, query, duelIDs, userID)
	if err != nil {
		return nil, fmt.Errorf("изменения рейтинга пользователя %d в дуэлях: %w", userID, err)
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var delta int
		if err := rows.Scan(&id, &delta); err != nil {
			return nil, fmt.Errorf("чтение изменения рейтинга: %w", err)
		}
		result[id] = delta
	}
	return result, rows.Err()
}
