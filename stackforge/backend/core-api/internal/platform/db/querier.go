// Package db — общий инфраструктурный пакет: абстракция над подмножеством
// методов pgx, которым реально пользуются репозитории доменов. Нужен для
// transactional outbox (см. internal/outbox) — сохранение агрегата и запись
// события в core.event_outbox должны закоммититься вместе или не
// закоммититься вовсе, а значит репозиторию и outbox.Enqueue нужно уметь
// работать как с обычным *pgxpool.Pool, так и с pgx.Tx одной и той же
// сигнатурой методов.
package db

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Querier — общее подмножество методов *pgxpool.Pool и pgx.Tx, которое
// используют репозитории доменов (см. internal/enrollment/repository.go,
// internal/users/repository.go, internal/invites/repository.go — только
// QueryRow/Query/Exec, ни транзакций, ни CopyFrom/SendBatch репозитории
// напрямую не используют). Позволяет репозиторию одинаково работать и вне
// транзакции (обычный *pgxpool.Pool), и внутри неё (pgx.Tx).
type Querier interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Компиляторные проверки: и *pgxpool.Pool, и pgx.Tx обязаны удовлетворять
// Querier без адаптеров — если сигнатуры разойдутся при обновлении pgx,
// сборка упадёт здесь, а не в случайном репозитории.
var (
	_ Querier = (*pgxpool.Pool)(nil)
	_ Querier = (pgx.Tx)(nil)
)
