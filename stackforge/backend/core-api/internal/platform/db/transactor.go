package db

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Transactor — порт, которым application-слой модуля запускает код в
// транзакции, не зная о *pgxpool.Pool/pgx.Tx напрямую (конкретный драйвер
// БД — деталь адаптера, не бизнес-логики). Единственная реализация —
// pgxTransactor ниже, тонкая обёртка над WithTx.
type Transactor interface {
	WithinTx(ctx context.Context, fn func(q Querier) error) error
}

type pgxTransactor struct {
	pool *pgxpool.Pool
}

func NewTransactor(pool *pgxpool.Pool) Transactor {
	return pgxTransactor{pool: pool}
}

func (t pgxTransactor) WithinTx(ctx context.Context, fn func(q Querier) error) error {
	return WithTx(ctx, t.pool, func(tx pgx.Tx) error { return fn(tx) })
}
