// Package redis — реализация notificationsport.Signaler поверх Redis Pub/Sub.
// Каждый процесс держит ровно одно соединение-подписку (PSUBSCRIBE на все
// каналы пользователей) и раздаёт сигналы своим SSE-потокам сам — а не по
// соединению Redis на каждую открытую вкладку.
package redis

import (
	"context"
	"log/slog"
	"strconv"
	"strings"
	"sync"

	goredis "github.com/redis/go-redis/v9"

	notificationsport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/notifications/application/port"
)

const channelPrefix = "notifications:user:"

type Signaler struct {
	client *goredis.Client

	once sync.Once
	mu   sync.Mutex
	subs map[int64]map[chan struct{}]struct{}
}

func NewSignaler(client *goredis.Client) *Signaler {
	return &Signaler{client: client, subs: make(map[int64]map[chan struct{}]struct{})}
}

var _ notificationsport.Signaler = (*Signaler)(nil)

func (s *Signaler) Signal(ctx context.Context, userID int64) error {
	return s.client.Publish(ctx, channelPrefix+strconv.FormatInt(userID, 10), "changed").Err()
}

// Subscribe лениво поднимает общую подписку процесса: worker сигналы только
// публикует и соединение-подписку не держит.
func (s *Signaler) Subscribe(userID int64) (<-chan struct{}, func()) {
	s.once.Do(func() { go s.listen() })

	ch := make(chan struct{}, 1)
	s.mu.Lock()
	if s.subs[userID] == nil {
		s.subs[userID] = make(map[chan struct{}]struct{})
	}
	s.subs[userID][ch] = struct{}{}
	s.mu.Unlock()

	return ch, func() {
		s.mu.Lock()
		delete(s.subs[userID], ch)
		if len(s.subs[userID]) == 0 {
			delete(s.subs, userID)
		}
		s.mu.Unlock()
	}
}

// listen живёт до конца процесса; go-redis сам переподключается и
// переподписывается после обрыва. Сигналы, пропущенные в момент обрыва,
// догоняет запасной поллинг колокольчика.
func (s *Signaler) listen() {
	ps := s.client.PSubscribe(context.Background(), channelPrefix+"*")
	for msg := range ps.Channel() {
		userID, err := strconv.ParseInt(strings.TrimPrefix(msg.Channel, channelPrefix), 10, 64)
		if err != nil {
			slog.Warn("notifications: канал с непонятным id", "channel", msg.Channel)
			continue
		}
		s.mu.Lock()
		for ch := range s.subs[userID] {
			// Буфер 1: несколько сигналов подряд схлопываются в один —
			// клиенту всё равно перечитывать список целиком.
			select {
			case ch <- struct{}{}:
			default:
			}
		}
		s.mu.Unlock()
	}
}
