// Package outbox — запись доменных событий в core.event_outbox
// (transactional outbox). Публикация в RabbitMQ — отдельный шаг, за него
// отвечает internal/broker.Broker.StartRelay; здесь только запись строки,
// призванная быть частью той же транзакции, что и изменение агрегата.
package outbox

import (
	"context"
	"encoding/json"
	"fmt"

	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
)

// Enqueue пишет событие в core.event_outbox — вызывающая сторона обязана
// передать q, полученный из той же транзакции, что и сохранение агрегата
// (см. db.WithTx), иначе гарантия доставки не работает: событие должно либо
// закоммититься вместе с изменением агрегата, либо не закоммититься вовсе.
func Enqueue(ctx context.Context, q db.Querier, name string, payload any) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("сериализация события %s: %w", name, err)
	}

	const query = `INSERT INTO core.event_outbox (name, payload) VALUES ($1, $2)`
	if _, err := q.Exec(ctx, query, name, body); err != nil {
		return fmt.Errorf("запись события %s в outbox: %w", name, err)
	}
	return nil
}
