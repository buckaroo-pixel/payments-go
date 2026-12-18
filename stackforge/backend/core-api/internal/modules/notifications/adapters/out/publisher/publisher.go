// Package publisher — исходящий адаптер публикации событий notifications:
// тонкая обёртка над общим outbox-паблишером (запись в той же транзакции).
package publisher

import (
	"context"

	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/event"
)

type Publisher struct{ inner event.Publisher }

func New(inner event.Publisher) *Publisher { return &Publisher{inner: inner} }

func (p *Publisher) Publish(ctx context.Context, q db.Querier, e event.Event) error {
	return p.inner.Publish(ctx, q, e)
}
