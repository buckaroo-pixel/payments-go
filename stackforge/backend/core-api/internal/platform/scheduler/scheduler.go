// Package scheduler — отложенные события. У события есть назначенное время; воркер
// просыпается к ближайшему такому времени и публикует всё созревшее одной пачкой в
// outbox (дальше обычный путь: релей → RabbitMQ → подписчики). Так срок наступает как
// событие, а не как «проверка раз в N минут»: ни лишних пробуждений, ни задержки до
// следующего тика.
//
// Как это работает:
//   - Schedule кладёт события в core.scheduled_events (в транзакции вызывающего) и
//     шлёт NOTIFY — спящий воркер просыпается сразу и пересчитывает ближайшее время;
//   - Dispatcher.Run спит до ближайшего fire_at (но не дольше maxSleep — страховка на
//     потерянное уведомление), затем FireDue публикует созревшее пачками по batch
//     штук: одна транзакция на пачку, FOR UPDATE SKIP LOCKED — несколько реплик
//     воркера не мешают друг другу и не публикуют одно событие дважды;
//   - dedup_key уникален: повторная постановка того же события ничего не дублирует,
//     а сработавшее остаётся в таблице историей (иначе пересохранённое расписание
//     запустило бы его снова); CancelScope отменяет несработавшие события владельца.
package scheduler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/outbox"
)

// channel — канал Postgres LISTEN/NOTIFY, по которому будится воркер.
const channel = "scheduled_events"

// Item — событие с назначенным временем.
type Item struct {
	// Scope — владелец группы событий; CancelScope отменяет несработавшие по нему.
	Scope string
	// Key — ключ идемпотентности: событие с тем же ключом повторно не ставится.
	Key string
	// Name — имя события (routing key), Payload — его тело (сериализуется в JSON).
	Name    string
	Payload any
	FireAt  time.Time
}

// Schedule ставит события в очередь в транзакции q. Событие с уже существующим
// ключом (в том числе уже сработавшее) пропускается. После коммита транзакции
// воркер получает NOTIFY и учитывает новое ближайшее время.
func Schedule(ctx context.Context, q db.Querier, items []Item) error {
	for _, it := range items {
		body, err := json.Marshal(it.Payload)
		if err != nil {
			return fmt.Errorf("сериализация отложенного события %s: %w", it.Name, err)
		}
		if _, err := q.Exec(ctx, `
			INSERT INTO core.scheduled_events (scope, dedup_key, name, payload, fire_at)
			VALUES ($1, $2, $3, $4, $5)
			ON CONFLICT (dedup_key) DO NOTHING`, it.Scope, it.Key, it.Name, body, it.FireAt); err != nil {
			return fmt.Errorf("постановка отложенного события %s: %w", it.Name, err)
		}
	}
	if len(items) > 0 {
		// NOTIFY доставляется только после коммита транзакции.
		if _, err := q.Exec(ctx, `SELECT pg_notify($1, '')`, channel); err != nil {
			return fmt.Errorf("уведомление планировщика: %w", err)
		}
	}
	return nil
}

// CancelScope отменяет несработавшие события владельца (например, при смене
// расписания потока перед постановкой новых). Сработавшие остаются историей.
func CancelScope(ctx context.Context, q db.Querier, scope string) error {
	if _, err := q.Exec(ctx, `DELETE FROM core.scheduled_events WHERE scope = $1 AND fired_at IS NULL`, scope); err != nil {
		return fmt.Errorf("отмена отложенных событий %s: %w", scope, err)
	}
	return nil
}

// Config — настройки Dispatcher.
type Config struct {
	// BatchSize — сколько событий публикуется за одну транзакцию (пачка).
	BatchSize int
	// MaxSleep — самый долгий сон воркера: страховка на случай потерянного NOTIFY
	// (разрыв соединения LISTEN) — новое событие подхватится не позже чем через него.
	MaxSleep time.Duration
	// Retention — как долго хранить сработавшие события (история для дедупликации).
	Retention time.Duration
}

func (c Config) withDefaults() Config {
	if c.BatchSize <= 0 {
		c.BatchSize = 500
	}
	if c.MaxSleep <= 0 {
		c.MaxSleep = time.Minute
	}
	if c.Retention <= 0 {
		c.Retention = 30 * 24 * time.Hour
	}
	return c
}

// Dispatcher — воркер планировщика.
type Dispatcher struct {
	pool *pgxpool.Pool
	cfg  Config
	log  *slog.Logger
}

func NewDispatcher(pool *pgxpool.Pool, cfg Config, log *slog.Logger) *Dispatcher {
	if log == nil {
		log = slog.Default()
	}
	return &Dispatcher{pool: pool, cfg: cfg.withDefaults(), log: log}
}

// FireDue публикует в outbox все события, назначенные на now или раньше, пачками
// по BatchSize, и возвращает их число. Одна транзакция на пачку: публикация и
// отметка fired_at атомарны, SKIP LOCKED не даёт двум репликам взять одно событие.
func (d *Dispatcher) FireDue(ctx context.Context, now time.Time) (int, error) {
	total := 0
	for {
		n, err := d.fireBatch(ctx, now)
		total += n
		if err != nil {
			return total, err
		}
		if n < d.cfg.BatchSize {
			return total, nil
		}
	}
}

func (d *Dispatcher) fireBatch(ctx context.Context, now time.Time) (int, error) {
	fired := 0
	err := db.NewTransactor(d.pool).WithinTx(ctx, func(q db.Querier) error {
		rows, err := q.Query(ctx, `
			SELECT id, name, payload FROM core.scheduled_events
			WHERE fired_at IS NULL AND fire_at <= $1
			ORDER BY fire_at, id
			LIMIT $2
			FOR UPDATE SKIP LOCKED`, now, d.cfg.BatchSize)
		if err != nil {
			return fmt.Errorf("выбор созревших событий: %w", err)
		}
		type due struct {
			id      int64
			name    string
			payload json.RawMessage
		}
		var batch []due
		for rows.Next() {
			var e due
			if err := rows.Scan(&e.id, &e.name, &e.payload); err != nil {
				rows.Close()
				return fmt.Errorf("чтение созревшего события: %w", err)
			}
			batch = append(batch, e)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		if len(batch) == 0 {
			return nil
		}
		ids := make([]int64, len(batch))
		for i, e := range batch {
			if err := outbox.Enqueue(ctx, q, e.name, e.payload); err != nil {
				return err
			}
			ids[i] = e.id
		}
		if _, err := q.Exec(ctx, `UPDATE core.scheduled_events SET fired_at = $2 WHERE id = ANY($1)`, ids, now); err != nil {
			return fmt.Errorf("отметка сработавших событий: %w", err)
		}
		fired = len(batch)
		return nil
	})
	return fired, err
}

// next — ближайшее назначенное время среди несработавших; nil — событий нет.
func (d *Dispatcher) next(ctx context.Context) (*time.Time, error) {
	var t *time.Time
	if err := d.pool.QueryRow(ctx, `SELECT min(fire_at) FROM core.scheduled_events WHERE fired_at IS NULL`).Scan(&t); err != nil {
		return nil, fmt.Errorf("ближайшее отложенное событие: %w", err)
	}
	return t, nil
}

// purge удаляет давно сработавшие события (история нужна только на срок, пока
// возможна повторная постановка того же ключа).
func (d *Dispatcher) purge(ctx context.Context, now time.Time) {
	if _, err := d.pool.Exec(ctx, `DELETE FROM core.scheduled_events WHERE fired_at IS NOT NULL AND fired_at < $1`, now.Add(-d.cfg.Retention)); err != nil {
		d.log.Warn("очистка сработавших отложенных событий", "error", err)
	}
}

// Run — цикл воркера: опубликовать созревшее, узнать ближайшее время, уснуть до него
// (или до NOTIFY о новом событии), повторить. Возвращается, когда ctx отменён.
func (d *Dispatcher) Run(ctx context.Context) {
	l := &listener{pool: d.pool, log: d.log}
	defer l.close()
	lastPurge := time.Time{}
	for ctx.Err() == nil {
		now := time.Now()
		if n, err := d.FireDue(ctx, now); err != nil {
			if ctx.Err() != nil {
				return
			}
			d.log.Error("публикация отложенных событий", "error", err, "published", n)
		} else if n > 0 {
			d.log.Info("отложенные события опубликованы", "count", n)
		}
		if now.Sub(lastPurge) > time.Hour {
			d.purge(ctx, now)
			lastPurge = now
		}

		wait := d.cfg.MaxSleep
		if next, err := d.next(ctx); err != nil {
			d.log.Error("планировщик: ближайшее событие", "error", err)
			wait = 5 * time.Second
		} else if next != nil {
			if until := time.Until(*next); until < wait {
				wait = until
			}
		}
		if wait < 0 {
			wait = 0
		}
		l.wait(ctx, wait)
	}
}

// listener держит соединение с LISTEN и умеет «спать до NOTIFY или таймаута». Если
// соединение пропало, сон идёт по таймеру, а соединение восстанавливается при
// следующем ожидании: потерянное уведомление не страшно, воркер всё равно проснётся
// не позже MaxSleep.
type listener struct {
	pool *pgxpool.Pool
	log  *slog.Logger
	conn *pgxpool.Conn
}

func (l *listener) ensure(ctx context.Context) bool {
	if l.conn != nil {
		return true
	}
	c, err := l.pool.Acquire(ctx)
	if err != nil {
		return false
	}
	if _, err := c.Exec(ctx, "LISTEN "+channel); err != nil {
		c.Release()
		return false
	}
	l.conn = c
	return true
}

func (l *listener) close() {
	if l.conn != nil {
		l.conn.Release()
		l.conn = nil
	}
}

// wait спит не дольше d, но просыпается раньше, если пришёл NOTIFY.
func (l *listener) wait(ctx context.Context, d time.Duration) {
	if !l.ensure(ctx) {
		sleep(ctx, d)
		return
	}
	wctx, cancel := context.WithTimeout(ctx, d)
	defer cancel()
	_, err := l.conn.Conn().WaitForNotification(wctx)
	switch {
	case err == nil:
		// проснулись по NOTIFY — цикл пересчитает ближайшее время
	case errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) || wctx.Err() != nil:
		// таймаут (пришло время) или остановка
	default:
		l.log.Warn("планировщик: LISTEN потерян, сон по таймеру", "error", err)
		l.conn.Conn().Close(context.Background())
		l.close()
		sleep(ctx, d)
	}
}

func sleep(ctx context.Context, d time.Duration) {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
	case <-t.C:
	}
}
