// Package event — общий порт доменных событий: модуль публикует Event, не
// зная про конкретный транспорт (RabbitMQ, outbox); единственный сегодняшний
// адаптер — OutboxPublisher, пишет в ту же транзакцию, что и агрегат.
package event

import (
	"context"

	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/outbox"
)

// Event — доменное событие любого модуля: имя (используется и как routing
// key в RabbitMQ, и как имя строки в event_outbox) плюс сериализуемая
// полезная нагрузка (сам тип, реализующий этот интерфейс).
type Event interface {
	Name() string
}

// Publisher — порт, которым application-слой модуля публикует события, не
// зная про outbox/RabbitMQ напрямую. Каждый модуль объявляет у себя в
// ports.go зависимость именно от этого интерфейса, а не от конкретного
// пакета outbox.
type Publisher interface {
	Publish(ctx context.Context, q db.Querier, e Event) error
}

type outboxPublisher struct{}

// NewOutboxPublisher — единственная сегодняшняя реализация Publisher:
// запись строки в core.event_outbox в той же транзакции, что и сохранение
// агрегата (гарантия доставки — см. platform/outbox, platform/broker).
func NewOutboxPublisher() Publisher {
	return outboxPublisher{}
}

func (outboxPublisher) Publish(ctx context.Context, q db.Querier, e Event) error {
	return outbox.Enqueue(ctx, q, e.Name(), e)
}
