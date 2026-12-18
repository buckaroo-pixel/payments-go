// Package adminstats — сводка платформы для «Обзора» админа: сколько людей
// пришло, активно, сдаёт решения и платит. Чистое чтение агрегатов одним
// запросом; доменной логики нет, поэтому не модуль.
package adminstats

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Stats — числа за последние 7 (люди, сдачи, записи) и 30 (деньги) суток.
type Stats struct {
	UsersTotal         int `json:"users_total"`
	NewUsers7d         int `json:"new_users_7d"`
	ActiveUsers7d      int `json:"active_users_7d"`
	Submissions7d      int `json:"submissions_7d"`
	Passed7d           int `json:"passed_7d"`
	Enrollments7d      int `json:"enrollments_7d"`
	PaidOrders30d      int `json:"paid_orders_30d"`
	RevenueRub30d      int `json:"revenue_rub_30d"`
	CompletedCourses7d int `json:"completed_courses_7d"`
}

// Reader читает сводку.
type Reader struct{ pool *pgxpool.Pool }

// New создаёт читателя поверх пула Postgres.
func New(pool *pgxpool.Pool) *Reader { return &Reader{pool: pool} }

// Get считает сводку. Пробные запуски (dry_run) в сдачи не входят — как и в
// статистике задач.
func (r *Reader) Get(ctx context.Context) (Stats, error) {
	var s Stats
	err := r.pool.QueryRow(ctx, `
SELECT
  (SELECT count(*) FROM core.users),
  (SELECT count(*) FROM core.users WHERE created_at >= now() - interval '7 days'),
  (SELECT count(*) FROM core.users WHERE last_seen_at >= now() - interval '7 days'),
  (SELECT count(*) FROM core.submissions WHERE NOT dry_run AND created_at >= now() - interval '7 days'),
  (SELECT count(*) FROM core.submissions WHERE NOT dry_run AND status = 'passed' AND created_at >= now() - interval '7 days'),
  (SELECT count(*) FROM core.enrollments WHERE enrolled_at >= now() - interval '7 days'),
  (SELECT count(*) FROM core.orders WHERE status = 'paid' AND paid_at >= now() - interval '30 days'),
  (SELECT COALESCE(sum(amount_rub), 0) FROM core.orders WHERE status = 'paid' AND paid_at >= now() - interval '30 days'),
  (SELECT count(*) FROM core.enrollments WHERE completed_at >= now() - interval '7 days')
`).Scan(&s.UsersTotal, &s.NewUsers7d, &s.ActiveUsers7d, &s.Submissions7d, &s.Passed7d, &s.Enrollments7d,
		&s.PaidOrders30d, &s.RevenueRub30d, &s.CompletedCourses7d)
	return s, err
}
