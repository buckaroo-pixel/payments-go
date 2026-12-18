package broker

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	amqp091 "github.com/rabbitmq/amqp091-go"

	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
)

// relayBatchSize — сколько неопубликованных событий забирает один тик
// релея. Небольшая пачка при частом тике держит FOR UPDATE SKIP LOCKED
// блокировки короткими.
const relayBatchSize = 100

// confirmTimeout — сколько ждать publisher confirm на одно сообщение.
// В норме подтверждение приходит за миллисекунды; таймаут нужен только
// чтобы не зависнуть навсегда, если брокер перестал отвечать — тогда
// строка просто останется неопубликованной и её заберёт следующий тик.
const confirmTimeout = 10 * time.Second

// relayIterationTimeout — потолок на одну итерацию релея, в том числе при
// остановке процесса (контекст итерации не отменяется вместе с ctx).
const relayIterationTimeout = 30 * time.Second

// StartRelay запускает фоновый цикл: раз в tick забирает неопубликованные
// события из core.event_outbox (FOR UPDATE SKIP LOCKED — чтобы второй
// инстанс core-api не подрался за одни и те же строки), публикует с
// publisher confirm и DeliveryMode: Persistent, на подтверждении помечает
// published_at. Без подтверждения строка остаётся неопубликованной и будет
// подобрана следующим тиком — это и есть ретрай, без отдельного
// backoff-механизма. Останавливается по отмене ctx.
func (b *Broker) StartRelay(ctx context.Context, pool *pgxpool.Pool, tick time.Duration) {
	b.wg.Add(1)
	go func() {
		defer b.wg.Done()
		ticker := time.NewTicker(tick)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				// Начатая итерация доводится до конца при остановке: publish+confirm
				// ограничены confirmTimeout, а недопубликованное подберёт следующий запуск.
				rctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), relayIterationTimeout)
				err := b.relayOnce(rctx, pool)
				cancel()
				if err != nil {
					log.Printf("релей событий: %v", err)
				}
			}
		}
	}()
}

// relayOnce — одна итерация релея.
//
// Осознанно разбита на два шага с разными транзакционными границами:
//
//  1. Короткая транзакция: SELECT ... FOR UPDATE SKIP LOCKED вычитывает
//     кандидатов и сразу коммитится, отпуская блокировки строк. Держать
//     транзакцию открытой на всё время publish+confirm (сетевой round-trip
//     до RabbitMQ) было бы неправильно — это надолго занимало бы
//     соединение из пула и блокировало бы строки без необходимости.
//  2. Публикация и обновление published_at — уже вне транзакции, по одному
//     сообщению. Из-за этого возможна редкая гонка: если когда-нибудь
//     появится второй инстанс core-api, оба релея могут между шагом 1 и
//     шагом 2 выбрать одну и ту же ещё неопубликованную строку и
//     опубликовать её дважды. Это ожидаемо и не является багом — ровно
//     для этого случая существует дедупликация на стороне подписчика
//     (core.event_processed, см. consumer.go): at-least-once на
//     публикации, exactly-once на обработке.
func (b *Broker) relayOnce(ctx context.Context, pool *pgxpool.Pool) error {
	var batch []Envelope
	err := db.WithTx(ctx, pool, func(tx pgx.Tx) error {
		const query = `
			SELECT id, name, payload, occurred_at
			FROM core.event_outbox
			WHERE published_at IS NULL
			ORDER BY occurred_at
			LIMIT $1
			FOR UPDATE SKIP LOCKED`
		rows, err := tx.Query(ctx, query, relayBatchSize)
		if err != nil {
			return fmt.Errorf("выборка неопубликованных событий: %w", err)
		}
		defer rows.Close()

		for rows.Next() {
			var e Envelope
			if err := rows.Scan(&e.ID, &e.Name, &e.Payload, &e.OccurredAt); err != nil {
				return fmt.Errorf("чтение события из outbox: %w", err)
			}
			batch = append(batch, e)
		}
		return rows.Err()
	})
	if err != nil {
		return err
	}

	for _, e := range batch {
		if err := b.publishAndMark(ctx, pool, e); err != nil {
			// Одно неудачное сообщение не должно останавливать весь тик —
			// остальные кандидаты пачки всё равно стоит попробовать
			// опубликовать сейчас, а не откладывать до следующего тика.
			log.Printf("публикация события %s (%s): %v", e.Name, e.ID, err)
		}
	}
	return nil
}

// publishAndMark публикует одно событие и, получив publisher confirm,
// помечает соответствующую строку outbox опубликованной.
func (b *Broker) publishAndMark(ctx context.Context, pool *pgxpool.Pool, e Envelope) error {
	body, err := json.Marshal(e)
	if err != nil {
		return fmt.Errorf("сериализация конверта: %w", err)
	}

	err = b.ch.PublishWithContext(ctx, Exchange, e.Name, false, false, amqp091.Publishing{
		ContentType:  "application/json",
		DeliveryMode: amqp091.Persistent,
		MessageId:    e.ID.String(),
		Timestamp:    e.OccurredAt,
		Body:         body,
	})
	if err != nil {
		return fmt.Errorf("публикация в RabbitMQ: %w", err)
	}

	confirmed, err := b.awaitConfirm(ctx)
	if err != nil {
		return err
	}
	if !confirmed {
		return fmt.Errorf("брокер не подтвердил приём сообщения")
	}

	return b.markPublished(ctx, pool, e.ID)
}

// awaitConfirm ждёт следующее publisher confirm с канала b.confirms.
// Публикует и ждёт подтверждения только релей, последовательно и из одной
// горутины, поэтому очередной элемент канала гарантированно относится к
// только что опубликованному сообщению.
func (b *Broker) awaitConfirm(ctx context.Context) (bool, error) {
	select {
	case <-ctx.Done():
		return false, ctx.Err()
	case confirm, ok := <-b.confirms:
		if !ok {
			return false, fmt.Errorf("канал подтверждений RabbitMQ закрыт")
		}
		return confirm.Ack, nil
	case <-time.After(confirmTimeout):
		return false, fmt.Errorf("не дождались подтверждения от RabbitMQ за %s", confirmTimeout)
	}
}

func (b *Broker) markPublished(ctx context.Context, pool *pgxpool.Pool, id uuid.UUID) error {
	const query = `UPDATE core.event_outbox SET published_at = now() WHERE id = $1`
	if _, err := pool.Exec(ctx, query, id); err != nil {
		return fmt.Errorf("отметка события %s опубликованным: %w", id, err)
	}
	return nil
}
