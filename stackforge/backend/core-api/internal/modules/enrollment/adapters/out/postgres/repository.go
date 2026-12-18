// Package postgres — реализация enrollmentport.Repository поверх Postgres.
package postgres

import (
	"context"
	"errors"
	"fmt"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/scope"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	enrollmentport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/enrollment/application/port"
	enrollmentdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/enrollment/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
)

type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

var _ enrollmentport.Repository = (*Repository)(nil)

// Save сохраняет агрегат целиком: без id — вставляет новую строку, иначе
// обновляет существующую (сейчас меняется только progress). q — обычный
// *pgxpool.Pool вне транзакции или pgx.Tx, когда сохранение должно
// закоммититься вместе с записью в outbox.
func (r *Repository) Save(ctx context.Context, q db.Querier, e *enrollmentdomain.Enrollment) error {
	if e.ID() == 0 {
		const query = `
			INSERT INTO core.enrollments (user_id, course_id, progress)
			VALUES ($1, $2, $3)
			ON CONFLICT (user_id, course_id) DO NOTHING
			RETURNING id, enrolled_at, updated_at`
		var id int64
		var enrolledAt, updatedAt = e.EnrolledAt(), e.UpdatedAt()
		err := q.QueryRow(ctx, query, e.UserID(), e.CourseID(), e.Progress().Int()).
			Scan(&id, &enrolledAt, &updatedAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return enrollmentport.ErrAlreadyEnrolled
		}
		if err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23503" {
				return enrollmentport.ErrCourseNotFound
			}
			return fmt.Errorf("запись пользователя %d на курс %d: %w", e.UserID(), e.CourseID(), err)
		}
		e.MarkPersisted(id, enrolledAt, updatedAt)
		return nil
	}

	const query = `
		UPDATE core.enrollments
		SET progress = $2, completed_at = COALESCE(completed_at, $3), updated_at = now()
		WHERE id = $1
		RETURNING updated_at`
	var updatedAt = e.UpdatedAt()
	err := q.QueryRow(ctx, query, e.ID(), e.Progress().Int(), e.CompletedAt()).Scan(&updatedAt)
	if err != nil {
		return fmt.Errorf("обновление энролла %d: %w", e.ID(), err)
	}
	e.MarkPersisted(e.ID(), e.EnrolledAt(), updatedAt)
	return nil
}

// Delete снимает запись; false — записи и не было.
func (r *Repository) Delete(ctx context.Context, userID, courseID int64) (bool, error) {
	tag, err := r.pool.Exec(ctx, `DELETE FROM core.enrollments WHERE user_id = $1 AND course_id = $2`, userID, courseID)
	if err != nil {
		return false, fmt.Errorf("снятие записи (user=%d, course=%d): %w", userID, courseID, err)
	}
	return tag.RowsAffected() > 0, nil
}

func (r *Repository) FindByUserAndCourse(ctx context.Context, userID, courseID int64) (*enrollmentdomain.Enrollment, error) {
	const query = `
		SELECT id, user_id, course_id, progress, completed_at, enrolled_at, updated_at
		FROM core.enrollments
		WHERE user_id = $1 AND course_id = $2`

	var id, uid, cid int64
	var progress int
	var completedAt *time.Time
	var enrolledAt, updatedAt time.Time
	err := r.pool.QueryRow(ctx, query, userID, courseID).Scan(
		&id, &uid, &cid, &progress, &completedAt, &enrolledAt, &updatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("поиск энролла (user=%d, course=%d): %w", userID, courseID, err)
	}
	return enrollmentdomain.Hydrate(id, uid, cid, enrollmentdomain.Progress(progress), completedAt, enrolledAt, updatedAt), nil
}

func (r *Repository) ListByUser(ctx context.Context, userID int64) ([]*enrollmentdomain.Enrollment, error) {
	const query = `
		SELECT id, user_id, course_id, progress, completed_at, enrolled_at, updated_at
		FROM core.enrollments
		WHERE user_id = $1
		ORDER BY enrolled_at DESC`
	return r.list(ctx, query, userID)
}

// ListByCourse пагинирован — ростер курса растёт вместе с набором студентов
// и может стать большим для популярного курса, в отличие от ListByUser
// (энроллы одного студента, всегда небольшое число). Keyset (cursor), не
// OFFSET — та же схема, что и у submissions; индекс — (course_id, id DESC)
// из миграции 000009.
func (r *Repository) ListByCourse(ctx context.Context, courseID int64, only scope.Filter, limit int, cursor int64) ([]*enrollmentdomain.Enrollment, int, error) {
	const countQuery = `SELECT count(*) FROM core.enrollments WHERE course_id = $1 AND (NOT $2::boolean OR user_id = ANY($3::bigint[]))`
	var total int
	if err := r.pool.QueryRow(ctx, countQuery, courseID, only.Restrict, only.IDs).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("подсчёт ростера курса %d: %w", courseID, err)
	}

	const query = `
		SELECT id, user_id, course_id, progress, completed_at, enrolled_at, updated_at
		FROM core.enrollments
		WHERE course_id = $1 AND ($3 = 0 OR id < $3) AND (NOT $4::boolean OR user_id = ANY($5::bigint[]))
		ORDER BY id DESC
		LIMIT $2`
	items, err := r.list(ctx, query, courseID, limit, cursor, only.Restrict, only.IDs)
	return items, total, err
}

func (r *Repository) ProgressFor(ctx context.Context, courseIDs, userIDs []int64) (map[int64]map[int64]int, error) {
	result := make(map[int64]map[int64]int, len(courseIDs))
	if len(courseIDs) == 0 || len(userIDs) == 0 {
		return result, nil
	}
	const query = `
		SELECT course_id, user_id, progress
		FROM core.enrollments
		WHERE course_id = ANY($1) AND user_id = ANY($2)`
	rows, err := r.pool.Query(ctx, query, courseIDs, userIDs)
	if err != nil {
		return nil, fmt.Errorf("прогресс записей на курсы: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var courseID, userID int64
		var progress int
		if err := rows.Scan(&courseID, &userID, &progress); err != nil {
			return nil, fmt.Errorf("чтение прогресса записи: %w", err)
		}
		if result[courseID] == nil {
			result[courseID] = make(map[int64]int)
		}
		result[courseID][userID] = progress
	}
	return result, rows.Err()
}

// CountByCourses — число записанных на каждый курс (витрина «Курсы»).
func (r *Repository) CountByCourses(ctx context.Context, courseIDs []int64) (map[int64]int, error) {
	result := make(map[int64]int, len(courseIDs))
	if len(courseIDs) == 0 {
		return result, nil
	}
	const query = `
		SELECT course_id, count(*)
		FROM core.enrollments
		WHERE course_id = ANY($1)
		GROUP BY course_id`
	rows, err := r.pool.Query(ctx, query, courseIDs)
	if err != nil {
		return nil, fmt.Errorf("число записанных на курсы: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var courseID int64
		var n int
		if err := rows.Scan(&courseID, &n); err != nil {
			return nil, fmt.Errorf("чтение числа записанных: %w", err)
		}
		result[courseID] = n
	}
	return result, rows.Err()
}

func (r *Repository) list(ctx context.Context, query string, args ...any) ([]*enrollmentdomain.Enrollment, error) {
	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("список энроллов: %w", err)
	}
	defer rows.Close()

	var list []*enrollmentdomain.Enrollment
	for rows.Next() {
		var id, uid, cid int64
		var progress int
		var completedAt *time.Time
		var enrolledAt, updatedAt time.Time
		if err := rows.Scan(&id, &uid, &cid, &progress, &completedAt, &enrolledAt, &updatedAt); err != nil {
			return nil, fmt.Errorf("чтение энролла: %w", err)
		}
		list = append(list, enrollmentdomain.Hydrate(id, uid, cid, enrollmentdomain.Progress(progress), completedAt, enrolledAt, updatedAt))
	}
	return list, rows.Err()
}

func (r *Repository) FindByID(ctx context.Context, id int64) (*enrollmentdomain.Enrollment, error) {
	var uid, cid int64
	var progress int
	var completedAt *time.Time
	var enrolledAt, updatedAt time.Time
	err := r.pool.QueryRow(ctx, `
		SELECT user_id, course_id, progress, completed_at, enrolled_at, updated_at
		FROM core.enrollments WHERE id = $1`, id).Scan(&uid, &cid, &progress, &completedAt, &enrolledAt, &updatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("поиск энролла %d: %w", id, err)
	}
	return enrollmentdomain.Hydrate(id, uid, cid, enrollmentdomain.Progress(progress), completedAt, enrolledAt, updatedAt), nil
}
