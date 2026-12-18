package broker

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

// Envelope — то, что реально едет по RabbitMQ: обёртка вокруг сериализо-
// ванного events.Event. ID совпадает со строкой core.event_outbox (и,
// соответственно, со значением, по которому дедуплицирует consumer через
// core.event_processed) — один и тот же идентификатор от записи в outbox
// до обработки на другом конце.
type Envelope struct {
	ID         uuid.UUID       `json:"id"`
	Name       string          `json:"name"`
	OccurredAt time.Time       `json:"occurred_at"`
	Payload    json.RawMessage `json:"payload"`
}
