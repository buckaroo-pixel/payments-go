// Package publisher — публикация событий demorequests через общий outbox.
package publisher

import (
	"context"

	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/event"
)

type Publisher struct {
	inner event.Publisher
}

func New(inner event.Publisher) *Publisher {
	return &Publisher{inner: inner}
}

func (p *Publisher) Publish(ctx context.Context, q db.Querier, e event.Event) error {
	return p.inner.Publish(ctx, q, e)
}
