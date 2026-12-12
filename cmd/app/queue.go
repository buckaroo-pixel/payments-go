package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	amqp "github.com/rabbitmq/amqp091-go"
	"os"
)

const queueName = "payments"

func broker() (*amqp.Connection, *amqp.Channel, error) {
	conn, err := amqp.Dial(os.Getenv("AMQP_URL"))
	if err != nil {
		return nil, nil, err
	}
	ch, err := conn.Channel()
	if err != nil {
		conn.Close()
		return nil, nil, err
	}
	_, err = ch.QueueDeclare(queueName, true, false, false, false, nil)
	if err != nil {
		ch.Close()
		conn.Close()
		return nil, nil, err
	}
	return conn, ch, nil
}
func (a *app) publishLoop() error {
	conn, ch, err := broker()
	if err != nil {
		return err
	}
	defer conn.Close()
	defer ch.Close()
	if err = ch.Confirm(false); err != nil {
		return err
	}
	confirms := ch.NotifyPublish(make(chan amqp.Confirmation, 1))
	closed := ch.NotifyClose(make(chan *amqp.Error, 1))
	for {
		select {
		case <-closed:
			return fmt.Errorf("publisher connection closed")
		default:
		}
		found, err := a.publishOne(ch, confirms)
		if err != nil {
			return err
		}
		if !found {
			time.Sleep(500 * time.Millisecond)
		}
	}
}
func (a *app) publishOne(ch *amqp.Channel, confirms <-chan amqp.Confirmation) (bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	tx, err := a.db.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(context.Background())
	var paymentID string
	err = tx.QueryRow(ctx, `SELECT payment_id FROM outbox WHERE available_at<=now() ORDER BY available_at FOR UPDATE SKIP LOCKED LIMIT 1`).Scan(&paymentID)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	// Durable queue + persistent message + broker confirmation.
	err = ch.PublishWithContext(ctx, "", queueName, false, false, amqp.Publishing{DeliveryMode: amqp.Persistent, ContentType: "text/plain", Body: []byte(paymentID)})
	if err != nil {
		return false, err
	}
	select {
	case confirmation, ok := <-confirms:
		if !ok || !confirmation.Ack {
			return false, fmt.Errorf("broker did not confirm message")
		}
	case <-ctx.Done():
		return false, ctx.Err()
	}
	// Crash before this commit -> publish again. Worker tolerates duplicates.
	if _, err = tx.Exec(ctx, "DELETE FROM outbox WHERE payment_id=$1", paymentID); err != nil {
		return false, err
	}
	return true, tx.Commit(ctx)
}
func (a *app) workLoop() error {
	conn, ch, err := broker()
	if err != nil {
		return err
	}
	defer conn.Close()
	defer ch.Close()
	if err = ch.Qos(1, 0, false); err != nil {
		return err
	}
	messages, err := ch.Consume(queueName, "", false, false, false, false, nil)
	if err != nil {
		return err
	}
	for msg := range messages {
		if err = a.process(string(msg.Body)); err != nil {
			slog.Error("worker failed; message will be requeued", "payment_id", string(msg.Body), "error", err)
			// Closing channel requeues the unacknowledged message; Compose restarts us.
			return err
		}
		if err = msg.Ack(false); err != nil {
			return err
		}
	}
	return fmt.Errorf("consumer connection closed")
}
