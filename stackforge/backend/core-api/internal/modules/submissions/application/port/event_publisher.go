package port

import (
	"context"

	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/event"
)

// EventPublisher — порт публикации доменных событий модуля submissions. Реализация
// (adapters/out/publisher) пишет событие в outbox в той же транзакции, что и
// сохранение агрегата.
type EventPublisher interface {
	Publish(ctx context.Context, q db.Querier, e event.Event) error
}
