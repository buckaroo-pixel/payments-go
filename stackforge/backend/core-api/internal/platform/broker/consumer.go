package broker

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	amqp091 "github.com/rabbitmq/amqp091-go"
)

// MaxRetries — сколько раз Subscribe повторит обработку сообщения (через
// собственный счётчик в заголовке retryCountHeader), прежде чем отправить
// его в dead-letter. Стандартный заголовок RabbitMQ x-death появляется
// только ПОСЛЕ первого попадания в dead-letter, поэтому для отсчёта попыток
// до этого момента используется свой заголовок.
const MaxRetries = 5

// retryCountHeader — заголовок, которым Subscribe считает попытки
// обработки одного сообщения (см. MaxRetries).
const retryCountHeader = "x-retry-count"

// prefetchCount — сколько неподтверждённых сообщений брокер может держать
// "в полёте" у одного подписчика (basic.qos). Без ограничения брокер
// вытолкнет в канал сразу все сообщения очереди, что при медленном
// handler'е раздувает память процесса без всякой пользы.
const prefetchCount = 20

// Subscribe объявляет durable-очередь queue с dead-letter-маршрутизацией на
// DeadLetterExchange, биндит её на Exchange по routingKeys и запускает
// consumer-горутину. consumer — стабильное имя логического подписчика
// (обычно совпадает с именем очереди, но не обязано) — используется как
// ключ дедупликации в core.event_processed: handler вызывается не более
// одного раза на event_id для данного consumer, повторные доставки того же
// id молча ack'аются без повторного вызова handler.
//
// Возвращает управление сразу после объявления топологии и запуска
// consumer-горутины; сама горутина обрабатывает сообщения по одному
// (без внутреннего параллелизма — так дедуп-проверка и ack остаются
// последовательными и не требуют дополнительной синхронизации) и
// останавливается по отмене ctx.
func Subscribe(
	ctx context.Context,
	b *Broker,
	pool *pgxpool.Pool,
	queue string,
	routingKeys []string,
	consumer string,
	handler func(ctx context.Context, e Envelope) error,
) error {
	// Отдельный канал для этого подписчика — не шарим канал b.ch, которым
	// пользуется релей для публикации: republish при ретрае (см. ниже)
	// тоже Publish, а конкурентный Publish с нескольких горутин на одном
	// канале amqp091-go не гарантирует безопасность.
	ch, err := b.conn.Channel()
	if err != nil {
		return fmt.Errorf("открытие канала RabbitMQ для подписчика %s: %w", consumer, err)
	}

	if err := ch.Qos(prefetchCount, 0, false); err != nil {
		return fmt.Errorf("настройка qos для подписчика %s: %w", consumer, err)
	}

	q, err := ch.QueueDeclare(queue, true /* durable */, false, false, false, amqp091.Table{
		"x-dead-letter-exchange": DeadLetterExchange,
	})
	if err != nil {
		return fmt.Errorf("объявление очереди %s: %w", queue, err)
	}

	for _, key := range routingKeys {
		if err := ch.QueueBind(q.Name, key, Exchange, false, nil); err != nil {
			return fmt.Errorf("биндинг очереди %s на ключ %s: %w", queue, key, err)
		}
	}

	deliveries, err := ch.Consume(q.Name, consumer, false /* autoAck */, false, false, false, nil)
	if err != nil {
		return fmt.Errorf("подписка на очередь %s: %w", queue, err)
	}

	b.wg.Add(1)
	go func() {
		defer b.wg.Done()
		runConsumer(ctx, ch, pool, q.Name, consumer, deliveries, handler)
	}()
	return nil
}

// handlerTimeout — потолок на обработку одного сообщения (обработчик + запись
// факта обработки), в том числе при остановке процесса.
const handlerTimeout = 60 * time.Second

// runConsumer — тело consumer-горутины.
func runConsumer(
	ctx context.Context,
	ch *amqp091.Channel,
	pool *pgxpool.Pool,
	queue string,
	consumer string,
	deliveries <-chan amqp091.Delivery,
	handler func(ctx context.Context, e Envelope) error,
) {
	for {
		select {
		case <-ctx.Done():
			return
		case msg, ok := <-deliveries:
			if !ok {
				return
			}
			// Обработка идёт на отдельном контексте: остановка процесса (отмена
			// ctx) перестаёт брать новые сообщения, но уже начатое доводит до
			// конца — иначе обработчик обрывался бы на полуслове и сообщение
			// шло на повтор. Предел — handlerTimeout.
			hctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), handlerTimeout)
			handleDelivery(hctx, ch, pool, queue, consumer, msg, handler)
			cancel()
		}
	}
}

func handleDelivery(
	ctx context.Context,
	ch *amqp091.Channel,
	pool *pgxpool.Pool,
	queue string,
	consumer string,
	msg amqp091.Delivery,
	handler func(ctx context.Context, e Envelope) error,
) {
	var e Envelope
	if err := json.Unmarshal(msg.Body, &e); err != nil {
		// Сообщение не разбирается как Envelope — повтор не поможет,
		// сразу в dead-letter вместо траты попыток ретрая.
		log.Printf("подписчик %s: не удалось разобрать сообщение: %v", consumer, err)
		if nackErr := msg.Nack(false, false); nackErr != nil {
			log.Printf("подписчик %s: nack неразбираемого сообщения: %v", consumer, nackErr)
		}
		return
	}

	done, err := alreadyProcessed(ctx, pool, consumer, e.ID)
	if err != nil {
		log.Printf("подписчик %s: проверка дедупликации события %s: %v", consumer, e.ID, err)
		retryOrDeadLetter(ch, queue, consumer, msg)
		return
	}
	if done {
		if err := msg.Ack(false); err != nil {
			log.Printf("подписчик %s: ack уже обработанного события %s: %v", consumer, e.ID, err)
		}
		return
	}

	if err := safeHandle(ctx, e, handler); err != nil {
		log.Printf("подписчик %s: обработка события %s (%s): %v", consumer, e.ID, e.Name, err)
		retryOrDeadLetter(ch, queue, consumer, msg)
		return
	}

	if err := markProcessed(ctx, pool, consumer, e.ID); err != nil {
		// handler уже отработал успешно — важнее не потерять факт
		// обработки, чем избежать повторного вызова handler при следующей
		// доставке. Requeue без счётчика ретраев: это отдельный, редкий
		// случай (запись в БД не удалась сразу после успешной обработки),
		// не тот же код пути, что неудача самого handler'а.
		log.Printf("подписчик %s: запись факта обработки события %s: %v", consumer, e.ID, err)
		if nackErr := msg.Nack(false, true); nackErr != nil {
			log.Printf("подписчик %s: nack после неудачной отметки обработки: %v", consumer, nackErr)
		}
		return
	}

	if err := msg.Ack(false); err != nil {
		log.Printf("подписчик %s: ack события %s: %v", consumer, e.ID, err)
	}
}

// safeHandle — ловит панику внутри handler'а и превращает её в обычную
// ошибку по тому же пути ретрая/dead-letter, что и возвращённый err. Без
// этого баг в одном обработчике (например, nil-указатель на переставшую
// существовать сущность) валит весь процесс worker'а целиком — все
// консьюмеры разом, а не только сломанное сообщение (см. случай с
// notifications.ChallengedEvent, где так и произошло).
func safeHandle(ctx context.Context, e Envelope, handler func(ctx context.Context, e Envelope) error) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("паника в обработчике события %s (%s): %v", e.ID, e.Name, r)
		}
	}()
	return handler(ctx, e)
}

// retryOrDeadLetter — ретрай через собственный счётчик в заголовке (см.
// MaxRetries): пока лимит не исчерпан, сообщение публикуется заново в ту
// же очередь (через nameless exchange с routing key = имя очереди — это
// доставляет сообщение напрямую в очередь в обход биндингов) со счётчиком
// +1, а оригинальная доставка ack'ается. Не Nack(requeue=true): голый
// requeue вернул бы сообщение в очередь без изменения счётчика, и брокер
// тут же прислал бы его снова — тесный цикл без прогресса. После
// исчерпания лимита — Nack без requeue, что благодаря
// x-dead-letter-exchange на очереди отправляет сообщение в
// DeadLetterExchange.
func retryOrDeadLetter(ch *amqp091.Channel, queue, consumer string, msg amqp091.Delivery) {
	retries := retryCount(msg.Headers)
	if retries >= MaxRetries {
		log.Printf("подписчик %s: превышен лимит попыток (%d) для сообщения %q, отправляем в dead-letter", consumer, MaxRetries, msg.MessageId)
		if err := msg.Nack(false, false); err != nil {
			log.Printf("подписчик %s: nack в dead-letter: %v", consumer, err)
		}
		return
	}

	headers := amqp091.Table{}
	for k, v := range msg.Headers {
		headers[k] = v
	}
	// RabbitMQ ожидает конкретную разрядность целых в заголовках — int32
	// (см. amqp091.Table doc), поэтому не оставляем это платформенному int.
	headers[retryCountHeader] = int32(retries + 1)

	err := ch.PublishWithContext(context.Background(), "", queue, false, false, amqp091.Publishing{
		Headers:      headers,
		ContentType:  msg.ContentType,
		DeliveryMode: amqp091.Persistent,
		MessageId:    msg.MessageId,
		Timestamp:    msg.Timestamp,
		Body:         msg.Body,
	})
	if err != nil {
		log.Printf("подписчик %s: republish для ретрая сообщения %q: %v", consumer, msg.MessageId, err)
		// Republish не удался — откатываем оригинал через requeue=true,
		// иначе попытка потеряется бесследно; риск тесного цикла здесь
		// ниже, чем риск молчаливой потери сообщения.
		if nackErr := msg.Nack(false, true); nackErr != nil {
			log.Printf("подписчик %s: nack после неудачного republish: %v", consumer, nackErr)
		}
		return
	}

	if err := msg.Ack(false); err != nil {
		log.Printf("подписчик %s: ack оригинала после republish: %v", consumer, err)
	}
}

// retryCount читает счётчик попыток из заголовков доставки. Отсутствие
// заголовка (первая попытка) и нераспознанный тип трактуются как 0.
func retryCount(headers amqp091.Table) int {
	v, ok := headers[retryCountHeader]
	if !ok {
		return 0
	}
	switch n := v.(type) {
	case int32:
		return int(n)
	case int64:
		return int(n)
	case int:
		return int(n)
	case int16:
		return int(n)
	default:
		return 0
	}
}
