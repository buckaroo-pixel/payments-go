package redis

import (
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	goredis "github.com/redis/go-redis/v9"
)

// Повтор события ничего не накапливает (ZADD абсолютного значения), а
// старое событие, пришедшее после нового (ретрай уходит в хвост очереди),
// не откатывает прогресс.
func TestSetScoreRepeatAndReorder(t *testing.T) {
	srv := miniredis.RunT(t)
	client := goredis.NewClient(&goredis.Options{Addr: srv.Addr()})
	t.Cleanup(func() { _ = client.Close() })
	r := NewRepository(client)
	ctx := t.Context()
	t0 := time.Date(2026, 9, 29, 12, 0, 0, 0, time.UTC)

	for range 2 {
		if err := r.SetScore(ctx, 1, 7, 60, t0.Add(time.Minute)); err != nil {
			t.Fatal(err)
		}
	}
	if err := r.SetScore(ctx, 1, 7, 30, t0); err != nil { // устаревшее
		t.Fatal(err)
	}
	top, err := r.Top(ctx, 1, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(top) != 1 || top[0].Score != 60 {
		t.Fatalf("топ = %+v, ожидали одного участника с 60", top)
	}
	if err := r.SetScore(ctx, 1, 7, 45, t0.Add(2*time.Minute)); err != nil { // новее — прогресс мог и упасть (добавили задачи)
		t.Fatal(err)
	}
	top, _ = r.Top(ctx, 1, 10)
	if top[0].Score != 45 {
		t.Fatalf("счёт = %v, ожидали 45 от более нового события", top[0].Score)
	}
}

// Удаление аккаунта убирает участника из всех курсов и хэшей времён, других не трогает.
func TestRemoveUser(t *testing.T) {
	srv := miniredis.RunT(t)
	client := goredis.NewClient(&goredis.Options{Addr: srv.Addr()})
	t.Cleanup(func() { _ = client.Close() })
	r := NewRepository(client)
	ctx := t.Context()
	t0 := time.Now()
	for _, course := range []int64{1, 2} {
		if err := r.SetScore(ctx, course, 7, 50, t0); err != nil {
			t.Fatal(err)
		}
		if err := r.SetScore(ctx, course, 8, 40, t0); err != nil {
			t.Fatal(err)
		}
	}
	if err := r.RemoveUser(ctx, 7); err != nil {
		t.Fatal(err)
	}
	for _, course := range []int64{1, 2} {
		top, err := r.Top(ctx, course, 10)
		if err != nil {
			t.Fatal(err)
		}
		if len(top) != 1 || top[0].Member != "8" {
			t.Fatalf("курс %d: топ=%v, ожидали только участника 8", course, top)
		}
	}
	if err := r.RemoveUser(ctx, 7); err != nil {
		t.Fatalf("повторное удаление: %v", err)
	}
}
