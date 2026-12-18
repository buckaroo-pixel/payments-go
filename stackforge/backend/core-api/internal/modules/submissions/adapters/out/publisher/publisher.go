// Package publisher — исходящий адаптер публикации доменных событий модуля
// submissions: тонкая обёртка над общим outbox-паблишером платформы, гарантии
// доставки (запись в той же транзакции + relay в RabbitMQ) те же.
package publisher

import (
	"context"

	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/event"
)

// Publisher реализует submissionsport.EventPublisher.
type Publisher struct {
	inner event.Publisher
}

// New оборачивает общий паблишер платформы.
func New(inner event.Publisher) *Publisher {
	return &Publisher{inner: inner}
}

// Publish кладёт событие в outbox через переданный querier (транзакцию).
func (p *Publisher) Publish(ctx context.Context, q db.Querier, e event.Event) error {
	return p.inner.Publish(ctx, q, e)
}
