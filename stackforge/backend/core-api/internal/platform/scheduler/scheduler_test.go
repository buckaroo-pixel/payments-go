package scheduler_test

import (
	"context"
	"testing"
	"time"

	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db/dbtest"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/scheduler"
)

type payload struct {
	N int `json:"n"`
}

func setup(t *testing.T) (*scheduler.Dispatcher, db.Transactor, func(name string) int, string) {
	t.Helper()
	pool := dbtest.Pool(t)
	name := dbtest.Unique("sched.Test")
	scope := dbtest.Unique("scope")
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM core.scheduled_events WHERE name = $1`, name)
		_, _ = pool.Exec(context.Background(), `DELETE FROM core.event_outbox WHERE name = $1`, name)
	})
	outboxCount := func(n string) int {
		var c int
		if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM core.event_outbox WHERE name = $1`, n).Scan(&c); err != nil {
			t.Fatal(err)
		}
		return c
	}
	d := scheduler.NewDispatcher(pool, scheduler.Config{BatchSize: 3, MaxSleep: 2 * time.Second}, nil)
	_ = name
	return d, db.NewTransactor(pool), outboxCount, scope
}

// Созревшие события уходят в outbox пачками (BatchSize=3 — 7 событий за три транзакции),
// будущие остаются; повторный проход ничего не публикует; ключ идемпотентности не даёт
// поставить то же событие дважды, в том числе уже сработавшее.
func TestFireDueBatchesAndIdempotency(t *testing.T) {
	d, tx, outboxCount, scope := setup(t)
	ctx := context.Background()
	name := dbtest.Unique("sched.Fire")
	t.Cleanup(func() {
		pool := dbtest.Pool(t)
		_, _ = pool.Exec(context.Background(), `DELETE FROM core.scheduled_events WHERE name = $1`, name)
		_, _ = pool.Exec(context.Background(), `DELETE FROM core.event_outbox WHERE name = $1`, name)
	})
	now := time.Now().UTC()

	var items []scheduler.Item
	for i := 0; i < 7; i++ {
		items = append(items, scheduler.Item{Scope: scope, Key: dbtest.Unique("k"), Name: name, Payload: payload{N: i}, FireAt: now.Add(-time.Minute)})
	}
	future := scheduler.Item{Scope: scope, Key: dbtest.Unique("future"), Name: name, Payload: payload{N: 99}, FireAt: now.Add(time.Hour)}
	items = append(items, future)
	if err := tx.WithinTx(ctx, func(q db.Querier) error { return scheduler.Schedule(ctx, q, items) }); err != nil {
		t.Fatal(err)
	}

	n, err := d.FireDue(ctx, now)
	if err != nil || n != 7 || outboxCount(name) != 7 {
		t.Fatalf("созревших опубликовано %d (%v), в outbox %d, ожидали 7", n, err, outboxCount(name))
	}
	if n, _ := d.FireDue(ctx, now); n != 0 || outboxCount(name) != 7 {
		t.Fatalf("повторный проход: опубликовано %d, в outbox %d", n, outboxCount(name))
	}
	// То же событие (тот же ключ) повторно не ставится — ни несработавшее, ни сработавшее.
	if err := tx.WithinTx(ctx, func(q db.Querier) error { return scheduler.Schedule(ctx, q, items) }); err != nil {
		t.Fatal(err)
	}
	if n, _ := d.FireDue(ctx, now); n != 0 || outboxCount(name) != 7 {
		t.Fatalf("после повторной постановки: опубликовано %d, в outbox %d", n, outboxCount(name))
	}
	// Будущее срабатывает, когда придёт его время.
	if n, _ := d.FireDue(ctx, now.Add(2*time.Hour)); n != 1 || outboxCount(name) != 8 {
		t.Fatalf("будущее событие: опубликовано %d, в outbox %d", n, outboxCount(name))
	}
}

// CancelScope отменяет несработавшие события владельца и не трогает сработавшие.
func TestCancelScope(t *testing.T) {
	d, tx, outboxCount, scope := setup(t)
	ctx := context.Background()
	name := dbtest.Unique("sched.Cancel")
	t.Cleanup(func() {
		pool := dbtest.Pool(t)
		_, _ = pool.Exec(context.Background(), `DELETE FROM core.scheduled_events WHERE name = $1`, name)
		_, _ = pool.Exec(context.Background(), `DELETE FROM core.event_outbox WHERE name = $1`, name)
	})
	now := time.Now().UTC()
	put := func(key string, at time.Time) {
		if err := tx.WithinTx(ctx, func(q db.Querier) error {
			return scheduler.Schedule(ctx, q, []scheduler.Item{{Scope: scope, Key: key, Name: name, Payload: payload{}, FireAt: at}})
		}); err != nil {
			t.Fatal(err)
		}
	}
	put("fired-"+scope, now.Add(-time.Hour))
	if n, _ := d.FireDue(ctx, now); n != 1 {
		t.Fatalf("первое событие не сработало: %d", n)
	}
	put("pending-"+scope, now.Add(time.Hour))
	if err := tx.WithinTx(ctx, func(q db.Querier) error { return scheduler.CancelScope(ctx, q, scope) }); err != nil {
		t.Fatal(err)
	}
	if n, _ := d.FireDue(ctx, now.Add(2*time.Hour)); n != 0 {
		t.Fatalf("отменённое событие сработало: %d", n)
	}
	// Сработавшее осталось историей: его ключ не даёт поставить то же событие снова.
	put("fired-"+scope, now.Add(-time.Hour))
	if n, _ := d.FireDue(ctx, now.Add(2*time.Hour)); n != 0 || outboxCount(name) != 1 {
		t.Fatalf("сработавшее событие запустилось повторно: опубликовано %d, в outbox %d", n, outboxCount(name))
	}
}

// Воркер спит до ближайшего времени и просыпается по NOTIFY, когда ставят событие
// раньше: событие на «сейчас» публикуется за доли секунды, а не по истечении MaxSleep.
func TestRunWakesOnNotify(t *testing.T) {
	d, tx, outboxCount, scope := setup(t)
	name := dbtest.Unique("sched.Wake")
	t.Cleanup(func() {
		pool := dbtest.Pool(t)
		_, _ = pool.Exec(context.Background(), `DELETE FROM core.scheduled_events WHERE name = $1`, name)
		_, _ = pool.Exec(context.Background(), `DELETE FROM core.event_outbox WHERE name = $1`, name)
	})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { d.Run(ctx); close(done) }()
	t.Cleanup(func() { cancel(); <-done })

	time.Sleep(300 * time.Millisecond) // воркер заснул (событий нет — MaxSleep 2 с)
	if err := tx.WithinTx(context.Background(), func(q db.Querier) error {
		return scheduler.Schedule(context.Background(), q, []scheduler.Item{{Scope: scope, Key: dbtest.Unique("wake"), Name: name, Payload: payload{}, FireAt: time.Now().Add(-time.Second)}})
	}); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(1500 * time.Millisecond) // меньше MaxSleep: проснулся не по таймеру
	for time.Now().Before(deadline) {
		if outboxCount(name) == 1 {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("воркер не проснулся по NOTIFY вовремя")
}

// Событие в ближайшем будущем срабатывает в назначенное время без внешнего толчка.
func TestRunFiresAtScheduledTime(t *testing.T) {
	d, tx, outboxCount, scope := setup(t)
	name := dbtest.Unique("sched.At")
	t.Cleanup(func() {
		pool := dbtest.Pool(t)
		_, _ = pool.Exec(context.Background(), `DELETE FROM core.scheduled_events WHERE name = $1`, name)
		_, _ = pool.Exec(context.Background(), `DELETE FROM core.event_outbox WHERE name = $1`, name)
	})
	at := time.Now().Add(800 * time.Millisecond)
	if err := tx.WithinTx(context.Background(), func(q db.Querier) error {
		return scheduler.Schedule(context.Background(), q, []scheduler.Item{{Scope: scope, Key: dbtest.Unique("at"), Name: name, Payload: payload{}, FireAt: at}})
	}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { d.Run(ctx); close(done) }()
	t.Cleanup(func() { cancel(); <-done })

	time.Sleep(300 * time.Millisecond)
	if outboxCount(name) != 0 {
		t.Fatal("событие сработало раньше назначенного времени")
	}
	deadline := time.Now().Add(1500 * time.Millisecond)
	for time.Now().Before(deadline) {
		if outboxCount(name) == 1 {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("событие не сработало в назначенное время")
}
