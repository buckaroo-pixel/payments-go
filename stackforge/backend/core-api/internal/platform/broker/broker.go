// Package broker — надёжная доставка доменных событий через RabbitMQ поверх
// transactional outbox (см. platform/outbox): Broker.StartRelay публикует
// накопленные в core.event_outbox события, Subscribe подписывает
// обработчик на них с дедупликацией по core.event_processed. События
// реализуют общий интерфейс platform/event.Event — доменам достаточно
// определить структуру с методом Name(), сама публикация идёт через
// platform/event.Publisher (см. каждый Service).
package broker

import (
	"context"
	"fmt"
	"sync"
	"time"

	amqp091 "github.com/rabbitmq/amqp091-go"
)

// Exchange — основной topic-exchange, в который релей публикует все
// доменные события; routing key — имя события (Envelope.Name), например
// "enrollment.StudentEnrolled". Topic, а не fanout/direct — чтобы
// подписчики могли биндиться по маске ("enrollment.*"), не перечисляя
// каждое имя события отдельно.
const Exchange = "stackforge.events"

// DeadLetterExchange — куда попадают сообщения, исчерпавшие лимит ретраев
// (см. consumer.go). Fanout: единая точка для "ядовитых" сообщений
// независимо от того, из какой рабочей очереди они пришли.
const DeadLetterExchange = "stackforge.events.dlx"

// deadLetterQueue — единственная очередь, забинденная на DeadLetterExchange.
const deadLetterQueue = "stackforge.events.dead"

// Broker держит AMQP-соединение и канал, используемые релеем (publish) —
// один канал на процесс достаточно для текущего объёма (см. amqp091-go
// docs: канал не потокобезопасен для конкурентной публикации, но
// конкурентного Publish у нас нет — публикует только релей, последова-
// тельно, одной горутиной). Consume использует отдельные каналы — см.
// Subscribe в consumer.go, канал publish не шарится с consume.
type Broker struct {
	conn *amqp091.Connection
	ch   *amqp091.Channel

	// confirms — подписка на подтверждения публикаций текущего канала,
	// заводится один раз в Connect (см. ch.NotifyPublish), а не на каждое
	// сообщение — так рекомендует сама библиотека.
	confirms chan amqp091.Confirmation

	// wg — фоновые горутины брокера (подписчики, релей): Wait дожидается их
	// при остановке процесса, чтобы не обрывать обработку события на полуслове.
	wg sync.WaitGroup
}

// Connect открывает соединение с RabbitMQ, канал для публикации в режиме
// publisher confirms и объявляет топологию обменников/очередей, общую для
// всего процесса (exchange, dead-letter exchange и очередь). Топология
// рабочих очередей конкретных подписчиков объявляется отдельно, в
// Subscribe — Connect отвечает только за то, что нужно релею и что должно
// существовать до первого Subscribe.
func Connect(ctx context.Context, url string) (*Broker, error) {
	conn, err := amqp091.Dial(url)
	if err != nil {
		return nil, fmt.Errorf("подключение к RabbitMQ: %w", err)
	}

	ch, err := conn.Channel()
	if err != nil {
		conn.Close()
		return nil, fmt.Errorf("открытие канала RabbitMQ: %w", err)
	}

	// publisher confirms — обязательны для гарантированной доставки: без
	// них Publish не даёт узнать, реально ли брокер принял сообщение, а
	// значит релей не может решить, помечать ли строку outbox опубликованной.
	if err := ch.Confirm(false); err != nil {
		conn.Close()
		return nil, fmt.Errorf("включение publisher confirms: %w", err)
	}

	b := &Broker{
		conn:     conn,
		ch:       ch,
		confirms: ch.NotifyPublish(make(chan amqp091.Confirmation, 100)),
	}

	if err := b.declareTopology(); err != nil {
		conn.Close()
		return nil, err
	}
	return b, nil
}

// declareTopology объявляет общую для процесса топологию: основной
// exchange и dead-letter exchange с единственной привязанной к нему
// очередью. Идемпотентно (Declare/Bind в AMQP — не ошибка при повторе с
// теми же параметрами), поэтому безопасно вызывать при каждом Connect.
func (b *Broker) declareTopology() error {
	if err := b.ch.ExchangeDeclare(Exchange, "topic", true /* durable */, false, false, false, nil); err != nil {
		return fmt.Errorf("объявление exchange %s: %w", Exchange, err)
	}
	if err := b.ch.ExchangeDeclare(DeadLetterExchange, "fanout", true /* durable */, false, false, false, nil); err != nil {
		return fmt.Errorf("объявление dead-letter exchange: %w", err)
	}

	deadQ, err := b.ch.QueueDeclare(deadLetterQueue, true /* durable */, false, false, false, nil)
	if err != nil {
		return fmt.Errorf("объявление dead-letter очереди: %w", err)
	}
	if err := b.ch.QueueBind(deadQ.Name, "", DeadLetterExchange, false, nil); err != nil {
		return fmt.Errorf("биндинг dead-letter очереди: %w", err)
	}
	return nil
}

// Wait ждёт завершения фоновых горутин (после отмены контекста подписчиков и
// релея) не дольше timeout; false — не дождались. Вызывать до Close.
func (b *Broker) Wait(timeout time.Duration) bool {
	done := make(chan struct{})
	go func() { b.wg.Wait(); close(done) }()
	select {
	case <-done:
		return true
	case <-time.After(timeout):
		return false
	}
}

// Close закрывает канал и соединение. Порядок важен: закрытие соединения
// закрывает и все его каналы, но явное закрытие канала сначала даёт
// корректно долиться незавершённым confirm'ам.
func (b *Broker) Close() error {
	if err := b.ch.Close(); err != nil {
		b.conn.Close()
		return fmt.Errorf("закрытие канала RabbitMQ: %w", err)
	}
	if err := b.conn.Close(); err != nil {
		return fmt.Errorf("закрытие соединения RabbitMQ: %w", err)
	}
	return nil
}
