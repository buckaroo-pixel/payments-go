// Package postgres — реализация reviewsport.Repository поверх Postgres.
package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	reviewsport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/reviews/application/port"
	reviewsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/reviews/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
)

type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository { return &Repository{pool: pool} }

var _ reviewsport.Repository = (*Repository)(nil)

// Upsert — отзыв по ключу (курс, студент): новый создаётся, существующий правится
// (оценка, текст, updated_at), id и created_at остаются прежними.
func (r *Repository) Upsert(ctx context.Context, q db.Querier, rv *reviewsdomain.Review) error {
	var id int64
	var createdAt, updatedAt time.Time
	err := q.QueryRow(ctx, `
		INSERT INTO core.course_reviews (course_id, user_id, rating, body)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (course_id, user_id) DO UPDATE
		SET rating = EXCLUDED.rating, body = EXCLUDED.body, updated_at = now()
		RETURNING id, created_at, updated_at`, rv.CourseID(), rv.UserID(), rv.Rating(), rv.Body()).Scan(&id, &createdAt, &updatedAt)
	if err != nil {
		return fmt.Errorf("запись отзыва о курсе %d: %w", rv.CourseID(), err)
	}
	rv.MarkPersisted(id, createdAt, updatedAt)
	return nil
}

func scan(row pgx.Row) (*reviewsdomain.Review, error) {
	var id, courseID, userID int64
	var rating int
	var body string
	var createdAt, updatedAt time.Time
	if err := row.Scan(&id, &courseID, &userID, &rating, &body, &createdAt, &updatedAt); err != nil {
		return nil, err
	}
	return reviewsdomain.Hydrate(id, courseID, userID, rating, body, createdAt, updatedAt), nil
}

const columns = `id, course_id, user_id, rating, body, created_at, updated_at`

func (r *Repository) Find(ctx context.Context, courseID, userID int64) (*reviewsdomain.Review, error) {
	rv, err := scan(r.pool.QueryRow(ctx, `SELECT `+columns+` FROM core.course_reviews WHERE course_id = $1 AND user_id = $2`, courseID, userID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("отзыв пользователя %d о курсе %d: %w", userID, courseID, err)
	}
	return rv, nil
}

func (r *Repository) Delete(ctx context.Context, courseID, userID int64) (bool, error) {
	tag, err := r.pool.Exec(ctx, `DELETE FROM core.course_reviews WHERE course_id = $1 AND user_id = $2`, courseID, userID)
	if err != nil {
		return false, fmt.Errorf("удаление отзыва о курсе %d: %w", courseID, err)
	}
	return tag.RowsAffected() > 0, nil
}

func (r *Repository) List(ctx context.Context, courseID int64, limit int, cursor int64) ([]*reviewsdomain.Review, int, bool, error) {
	var total int
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM core.course_reviews WHERE course_id = $1`, courseID).Scan(&total); err != nil {
		return nil, 0, false, fmt.Errorf("число отзывов курса %d: %w", courseID, err)
	}
	// Читаем на один больше страницы — так видно, есть ли следующая.
	rows, err := r.pool.Query(ctx, `
		SELECT `+columns+` FROM core.course_reviews
		WHERE course_id = $1 AND ($3 = 0 OR id < $3)
		ORDER BY id DESC
		LIMIT $2`, courseID, limit+1, cursor)
	if err != nil {
		return nil, 0, false, fmt.Errorf("отзывы курса %d: %w", courseID, err)
	}
	defer rows.Close()
	list := make([]*reviewsdomain.Review, 0, limit)
	for rows.Next() {
		rv, err := scan(rows)
		if err != nil {
			return nil, 0, false, fmt.Errorf("чтение отзыва: %w", err)
		}
		list = append(list, rv)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, false, err
	}
	hasMore := len(list) > limit
	if hasMore {
		list = list[:limit]
	}
	return list, total, hasMore, nil
}

func (r *Repository) Summaries(ctx context.Context, courseIDs []int64) (map[int64]reviewsdomain.Summary, error) {
	out := make(map[int64]reviewsdomain.Summary, len(courseIDs))
	if len(courseIDs) == 0 {
		return out, nil
	}
	rows, err := r.pool.Query(ctx, `
		SELECT course_id, count(*), avg(rating)::float8
		FROM core.course_reviews WHERE course_id = ANY($1) GROUP BY course_id`, courseIDs)
	if err != nil {
		return nil, fmt.Errorf("сводка оценок курсов: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var s reviewsdomain.Summary
		if err := rows.Scan(&id, &s.Count, &s.Average); err != nil {
			return nil, fmt.Errorf("чтение сводки оценок: %w", err)
		}
		out[id] = s
	}
	return out, rows.Err()
}
