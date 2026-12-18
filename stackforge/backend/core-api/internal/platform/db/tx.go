package db

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// WithTx выполняет fn в транзакции: начинает её, вызывает fn с pgx.Tx (сам
// удовлетворяет Querier — репозиторий внутри fn работает с ним точно так
// же, как с обычным *pgxpool.Pool), коммитит при успехе. При ошибке — как
// от fn, так и при Begin/Commit — транзакция откатывается; Rollback после
// успешного Commit — no-op (pgx возвращает ErrTxClosed, который здесь
// осознанно игнорируется).
//
// Нужен в первую очередь для transactional outbox: сохранение агрегата и
// outbox.Enqueue должны попасть в базу одной транзакцией, иначе гарантия
// доставки события ломается (либо событие потеряно, либо опубликовано для
// несуществующего изменения).
func WithTx(ctx context.Context, pool *pgxpool.Pool, fn func(tx pgx.Tx) error) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("начало транзакции: %w", err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op, если транзакция уже закоммичена

	if err := fn(tx); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("коммит транзакции: %w", err)
	}
	return nil
}
