// Package postgres — реализация ordersport.Repository поверх Postgres.
package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	ordersport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/orders/application/port"
	ordersdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/orders/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
)

type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository { return &Repository{pool: pool} }

var _ ordersport.Repository = (*Repository)(nil)

// querier — переданная транзакция или, если её нет, пул.
func (r *Repository) querier(q db.Querier) db.Querier {
	if q == nil {
		return r.pool
	}
	return q
}

func (r *Repository) Create(ctx context.Context, q db.Querier, o *ordersdomain.Order) error {
	var id int64
	var createdAt, updatedAt time.Time
	err := q.QueryRow(ctx, `
		INSERT INTO core.orders (user_id, course_id, amount_rub, status, provider)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, created_at, updated_at`, o.UserID(), o.CourseID(), o.AmountRub(), string(o.Status()), o.Provider()).Scan(&id, &createdAt, &updatedAt)
	if err != nil {
		return fmt.Errorf("создание заказа на курс %d: %w", o.CourseID(), err)
	}
	o.MarkPersisted(id, createdAt, updatedAt)
	return nil
}

const columns = `id, COALESCE(user_id, 0), course_id, amount_rub, status, provider, COALESCE(provider_ref, ''), COALESCE(checkout_url, ''), created_at, updated_at, paid_at`

func scan(row pgx.Row) (*ordersdomain.Order, error) {
	var id, userID, courseID int64
	var amount int
	var status, provider, ref, url string
	var createdAt, updatedAt time.Time
	var paidAt *time.Time
	if err := row.Scan(&id, &userID, &courseID, &amount, &status, &provider, &ref, &url, &createdAt, &updatedAt, &paidAt); err != nil {
		return nil, err
	}
	return ordersdomain.Hydrate(id, userID, courseID, amount, ordersdomain.Status(status), provider, ref, url, createdAt, updatedAt, paidAt), nil
}

func (r *Repository) FindByID(ctx context.Context, id int64) (*ordersdomain.Order, error) {
	o, err := scan(r.pool.QueryRow(ctx, `SELECT `+columns+` FROM core.orders WHERE id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("заказ %d: %w", id, err)
	}
	return o, nil
}

func (r *Repository) LockPurchase(ctx context.Context, q db.Querier, userID, courseID int64) error {
	if _, err := q.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('order:' || ($1::bigint)::text || ':' || ($2::bigint)::text, 0))`, userID, courseID); err != nil {
		return fmt.Errorf("блокировка покупки: %w", err)
	}
	return nil
}

func (r *Repository) FindOpen(ctx context.Context, q db.Querier, userID, courseID int64, since time.Time) (*ordersdomain.Order, error) {
	o, err := scan(q.QueryRow(ctx, `
		SELECT `+columns+` FROM core.orders
		WHERE user_id = $1 AND course_id = $2 AND status = 'pending' AND created_at >= $3
		ORDER BY id DESC LIMIT 1`, userID, courseID, since))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("открытый заказ: %w", err)
	}
	return o, nil
}

func (r *Repository) SetCheckout(ctx context.Context, q db.Querier, id int64, url, ref string) error {
	if _, err := q.Exec(ctx, `UPDATE core.orders SET checkout_url = $2, provider_ref = NULLIF($3, ''), updated_at = now() WHERE id = $1`, id, url, ref); err != nil {
		return fmt.Errorf("оплата заказа %d: %w", id, err)
	}
	return nil
}

func (r *Repository) Transition(ctx context.Context, q db.Querier, id int64, from, to ordersdomain.Status, providerRef string) (bool, error) {
	tag, err := r.querier(q).Exec(ctx, `
		UPDATE core.orders
		SET status = $3, provider_ref = COALESCE(NULLIF($4, ''), provider_ref), updated_at = now(),
		    paid_at = CASE WHEN $3 = 'paid' THEN now() ELSE paid_at END
		WHERE id = $1 AND status = $2`, id, string(from), string(to), providerRef)
	if err != nil {
		return false, fmt.Errorf("переход заказа %d: %w", id, err)
	}
	return tag.RowsAffected() > 0, nil
}

func (r *Repository) LatestByUserCourse(ctx context.Context, userID, courseID int64) (*ordersdomain.Order, error) {
	o, err := scan(r.pool.QueryRow(ctx, `SELECT `+columns+` FROM core.orders WHERE user_id = $1 AND course_id = $2 ORDER BY id DESC LIMIT 1`, userID, courseID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("последний заказ: %w", err)
	}
	return o, nil
}

func (r *Repository) List(ctx context.Context, f ordersdomain.Filter, cursor int64, limit int) ([]*ordersdomain.Order, int, error) {
	where := `($1 = '' OR status = $1) AND ($2::bigint = 0 OR user_id = $2) AND ($3::bigint = 0 OR course_id = $3) AND ($4::bigint = 0 OR id = $4)`
	args := []any{string(f.Status), f.UserID, f.CourseID, f.OrderID}
	var total int
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM core.orders WHERE `+where, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("число заказов: %w", err)
	}
	rows, err := r.pool.Query(ctx, `SELECT `+columns+` FROM core.orders WHERE `+where+` AND ($5::bigint = 0 OR id < $5) ORDER BY id DESC LIMIT $6`, append(args, cursor, limit)...)
	if err != nil {
		return nil, 0, fmt.Errorf("список заказов: %w", err)
	}
	defer rows.Close()
	out := make([]*ordersdomain.Order, 0, limit)
	for rows.Next() {
		o, err := scan(rows)
		if err != nil {
			return nil, 0, fmt.Errorf("чтение заказа: %w", err)
		}
		out = append(out, o)
	}
	return out, total, rows.Err()
}

func (r *Repository) Summary(ctx context.Context) (ordersdomain.Summary, error) {
	rows, err := r.pool.Query(ctx, `SELECT status, count(*), COALESCE(sum(amount_rub), 0) FROM core.orders GROUP BY status`)
	if err != nil {
		return nil, fmt.Errorf("сводка заказов: %w", err)
	}
	defer rows.Close()
	out := ordersdomain.Summary{}
	for rows.Next() {
		var st string
		var s ordersdomain.StatusSummary
		if err := rows.Scan(&st, &s.Count, &s.AmountRub); err != nil {
			return nil, fmt.Errorf("чтение сводки заказов: %w", err)
		}
		out[ordersdomain.Status(st)] = s
	}
	return out, rows.Err()
}
