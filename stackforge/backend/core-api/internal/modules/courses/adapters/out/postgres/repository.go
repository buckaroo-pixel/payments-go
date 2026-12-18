// Package postgres — реализация coursesport.Repository поверх Postgres.
package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	coursesport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/courses/application/port"
	coursesdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/courses/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
)

type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

var _ coursesport.Repository = (*Repository)(nil)

// Save сохраняет агрегат целиком: если у Course ещё нет id — вставляет
// новую строку, иначе обновляет существующую. Это единственный способ
// записать курс в БД — точечных UPDATE снаружи агрегата нет. q передаётся
// вызывающей стороной — обычным *pgxpool.Pool вне транзакции или pgx.Tx,
// когда сохранение должно закоммититься вместе с записью в outbox.
func (r *Repository) Save(ctx context.Context, q db.Querier, c *coursesdomain.Course) error {
	if c.ID() == 0 {
		const query = `
			INSERT INTO core.courses (slug, title, description, highlights, type, state, audience, price_rub)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
			RETURNING id, created_at, updated_at`
		var id int64
		var createdAt, updatedAt = c.CreatedAt(), c.UpdatedAt()
		err := q.QueryRow(ctx, query, c.Slug().String(), c.Title(), c.Description(), c.Highlights(), string(c.Type()), string(c.State()), string(c.Audience()), c.PriceRub()).
			Scan(&id, &createdAt, &updatedAt)
		if err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" {
				return coursesport.ErrSlugExists
			}
			return fmt.Errorf("создание курса %q: %w", c.Slug(), err)
		}
		c.MarkPersisted(id, createdAt, updatedAt)
		return nil
	}

	// Только из того состояния, в котором курс прочитан (см.
	// coursesdomain, persistedState): переход, применённый параллельно,
	// не затирается.
	const query = `
		UPDATE core.courses
		SET title = $2, description = $3, highlights = $6, state = $4, audience = $7, price_rub = $8, updated_at = now()
		WHERE id = $1 AND state = $5
		RETURNING updated_at`
	var updatedAt = c.UpdatedAt()
	err := q.QueryRow(ctx, query, c.ID(), c.Title(), c.Description(), string(c.State()), string(c.PersistedState()), c.Highlights(), string(c.Audience()), c.PriceRub()).Scan(&updatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return coursesport.ErrConcurrentChange
	}
	if err != nil {
		return fmt.Errorf("обновление курса %d: %w", c.ID(), err)
	}
	c.MarkPersisted(c.ID(), c.CreatedAt(), updatedAt)
	return nil
}

func (r *Repository) FindByID(ctx context.Context, id int64) (*coursesdomain.Course, error) {
	const query = `
		SELECT id, slug, title, description, highlights, type, state, audience, price_rub, created_at, updated_at
		FROM core.courses
		WHERE id = $1`

	var pid int64
	var slug, title, description, courseType, state, audience string
	var priceRub int
	var highlights []string
	var createdAt, updatedAt time.Time
	err := r.pool.QueryRow(ctx, query, id).Scan(
		&pid, &slug, &title, &description, &highlights, &courseType, &state, &audience, &priceRub, &createdAt, &updatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("получение курса %d: %w", id, err)
	}
	return coursesdomain.Hydrate(pid, coursesdomain.Slug(slug), title, description, highlights, coursesdomain.Type(courseType), coursesdomain.State(state), coursesdomain.Offer{Audience: coursesdomain.Audience(audience), PriceRub: priceRub}, createdAt, updatedAt), nil
}

func (r *Repository) List(ctx context.Context) ([]*coursesdomain.Course, error) {
	const query = `
		SELECT id, slug, title, description, highlights, type, state, audience, price_rub, created_at, updated_at
		FROM core.courses
		ORDER BY created_at DESC`

	rows, err := r.pool.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("список курсов: %w", err)
	}
	defer rows.Close()

	var list []*coursesdomain.Course
	for rows.Next() {
		var id int64
		var slug, title, description, courseType, state, audience string
		var priceRub int
		var highlights []string
		var createdAt, updatedAt time.Time
		if err := rows.Scan(&id, &slug, &title, &description, &highlights, &courseType, &state, &audience, &priceRub, &createdAt, &updatedAt); err != nil {
			return nil, fmt.Errorf("чтение курса: %w", err)
		}
		list = append(list, coursesdomain.Hydrate(id, coursesdomain.Slug(slug), title, description, highlights, coursesdomain.Type(courseType), coursesdomain.State(state), coursesdomain.Offer{Audience: coursesdomain.Audience(audience), PriceRub: priceRub}, createdAt, updatedAt))
	}
	return list, rows.Err()
}

// Search — поиск по названию и описанию через триграммные индексы (см.
// миграцию 000038), точное совпадение и префикс названия — выше по списку,
// дальше по похожести. includeDrafts=false скрывает черновики прямо в
// запросе: видимость решает БД, а не постфильтр в памяти.
func (r *Repository) Search(ctx context.Context, q string, includeDrafts bool, limit int) ([]*coursesdomain.Course, error) {
	contains, prefix := db.LikePatterns(q)
	// Кандидаты ограничены: цена ранжирования не растёт с числом совпадений
	// (частое слово на большом каталоге иначе ранжирует десятки тысяч строк).
	// Сначала префиксные/точные совпадения названия, затем остальные.
	const query = `
		WITH cand AS (
			(SELECT id FROM core.courses WHERE ($4 OR state <> 'draft') AND lower(title) LIKE lower($3) LIMIT 100)
			UNION
			(SELECT id FROM core.courses WHERE ($4 OR state <> 'draft') AND (title ILIKE $2 OR description ILIKE $2) LIMIT 400)
		)
		SELECT id, slug, title, description, highlights, type, state, audience, price_rub, created_at, updated_at
		FROM core.courses
		WHERE id IN (SELECT id FROM cand)
		ORDER BY (lower(title) = lower($1)) DESC, (title ILIKE $3) DESC, similarity(title, $1) DESC, id
		LIMIT $5`
	rows, err := r.pool.Query(ctx, query, q, contains, prefix, includeDrafts, limit)
	if err != nil {
		return nil, fmt.Errorf("поиск курсов: %w", err)
	}
	defer rows.Close()
	list := []*coursesdomain.Course{}
	for rows.Next() {
		var id int64
		var slug, title, description, courseType, state, audience string
		var priceRub int
		var highlights []string
		var createdAt, updatedAt time.Time
		if err := rows.Scan(&id, &slug, &title, &description, &highlights, &courseType, &state, &audience, &priceRub, &createdAt, &updatedAt); err != nil {
			return nil, fmt.Errorf("чтение курса: %w", err)
		}
		list = append(list, coursesdomain.Hydrate(id, coursesdomain.Slug(slug), title, description, highlights, coursesdomain.Type(courseType), coursesdomain.State(state), coursesdomain.Offer{Audience: coursesdomain.Audience(audience), PriceRub: priceRub}, createdAt, updatedAt))
	}
	return list, rows.Err()
}

// ListDraftIDs — id черновиков: по ним поиск задач прячет их задачи от
// тех, кому черновики не видны.
func (r *Repository) ListDraftIDs(ctx context.Context) ([]int64, error) {
	rows, err := r.pool.Query(ctx, `SELECT id FROM core.courses WHERE state = 'draft'`)
	if err != nil {
		return nil, fmt.Errorf("id черновиков курсов: %w", err)
	}
	defer rows.Close()
	ids := []int64{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("чтение id курса: %w", err)
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// Delete возвращает false, если курс с таким id не найден.
func (r *Repository) Delete(ctx context.Context, id int64) (bool, error) {
	tag, err := r.pool.Exec(ctx, `DELETE FROM core.courses WHERE id = $1`, id)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && (pgErr.Code == "23001" || pgErr.Code == "23503") { // restrict_violation / foreign_key_violation
		return false, coursesport.ErrInUse
	}
	if err != nil {
		return false, fmt.Errorf("удаление курса %d: %w", id, err)
	}
	return tag.RowsAffected() > 0, nil
}
