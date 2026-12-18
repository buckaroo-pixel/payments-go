package redis

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	goredis "github.com/redis/go-redis/v9"
)

// Сигнал доходит только подписчикам своего пользователя, а после отписки
// канал больше не получает ничего.
func TestSignalerFanOut(t *testing.T) {
	srv := miniredis.RunT(t)
	client := goredis.NewClient(&goredis.Options{Addr: srv.Addr()})
	t.Cleanup(func() { _ = client.Close() })
	s := NewSignaler(client)

	mine, stopMine := s.Subscribe(7)
	other, stopOther := s.Subscribe(8)
	defer stopOther()

	// Подписка процесса поднимается асинхронно — публикуем, пока не дойдёт.
	ctx := context.Background()
	deadline := time.After(3 * time.Second)
	for got := false; !got; {
		if err := s.Signal(ctx, 7); err != nil {
			t.Fatalf("signal: %v", err)
		}
		select {
		case <-mine:
			got = true
		case <-deadline:
			t.Fatal("сигнал пользователю 7 не пришёл")
		case <-time.After(50 * time.Millisecond):
		}
	}
	select {
	case <-other:
		t.Fatal("сигнал пользователя 7 пришёл пользователю 8")
	case <-time.After(100 * time.Millisecond):
	}

	stopMine()
	if err := s.Signal(ctx, 7); err != nil {
		t.Fatalf("signal: %v", err)
	}
	select {
	case <-mine:
		t.Fatal("сигнал пришёл после отписки")
	case <-time.After(100 * time.Millisecond):
	}
}
