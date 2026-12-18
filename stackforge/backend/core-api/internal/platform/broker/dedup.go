package broker

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// alreadyProcessed проверяет, обрабатывал ли consumer это событие раньше
// (см. core.event_processed) — вызывается перед handler в handleDelivery,
// чтобы гарантировать не более одного вызова handler на event_id для
// данного consumer при повторной доставке того же сообщения (at-least-once
// на публикации, exactly-once на обработке).
func alreadyProcessed(ctx context.Context, pool *pgxpool.Pool, consumer string, eventID uuid.UUID) (bool, error) {
	const query = `SELECT EXISTS(SELECT 1 FROM core.event_processed WHERE consumer = $1 AND event_id = $2)`
	var exists bool
	if err := pool.QueryRow(ctx, query, consumer, eventID).Scan(&exists); err != nil {
		return false, fmt.Errorf("проверка обработки события %s подписчиком %s: %w", eventID, consumer, err)
	}
	return exists, nil
}

// markProcessed фиксирует факт успешной обработки события этим consumer'ом.
// ON CONFLICT DO NOTHING — на случай, если та же строка уже была вставлена
// параллельно (не должно происходить при последовательной обработке одной
// горутиной, но остаётся безопасным и без этого допущения).
func markProcessed(ctx context.Context, pool *pgxpool.Pool, consumer string, eventID uuid.UUID) error {
	const query = `INSERT INTO core.event_processed (consumer, event_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`
	if _, err := pool.Exec(ctx, query, consumer, eventID); err != nil {
		return fmt.Errorf("отметка события %s обработанным подписчиком %s: %w", eventID, consumer, err)
	}
	return nil
}
