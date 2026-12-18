package redis

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	goredis "github.com/redis/go-redis/v9"
)

// snapshotTTL — сколько живёт снимок порядка веток: за это время человек
// успевает долистать обсуждение; просроченный курсор — просьба перечитать
// первую страницу.
const snapshotTTL = 30 * time.Minute

func snapshotKey(token string) string { return "comments:order:" + token }

// Snapshots — снимки порядка корневых веток обсуждения (см.
// commentsport.OrderSnapshots): список id строкой через запятую под
// случайным токеном с TTL.
type Snapshots struct {
	client *goredis.Client
}

func NewSnapshots(client *goredis.Client) *Snapshots {
	return &Snapshots{client: client}
}

// Save сохраняет порядок и возвращает токен снимка.
func (s *Snapshots) Save(ctx context.Context, ids []int64) (string, error) {
	var b [12]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("токен снимка порядка: %w", err)
	}
	token := hex.EncodeToString(b[:])
	parts := make([]string, len(ids))
	for i, id := range ids {
		parts[i] = strconv.FormatInt(id, 10)
	}
	if err := s.client.Set(ctx, snapshotKey(token), strings.Join(parts, ","), snapshotTTL).Err(); err != nil {
		return "", fmt.Errorf("сохранение снимка порядка веток: %w", err)
	}
	return token, nil
}

// Load читает порядок по токену; found=false — снимок истёк или его не было.
func (s *Snapshots) Load(ctx context.Context, token string) ([]int64, bool, error) {
	raw, err := s.client.Get(ctx, snapshotKey(token)).Result()
	if errors.Is(err, goredis.Nil) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("чтение снимка порядка веток: %w", err)
	}
	ids := make([]int64, 0, strings.Count(raw, ",")+1)
	if raw == "" {
		return ids, true, nil
	}
	for _, p := range strings.Split(raw, ",") {
		id, err := strconv.ParseInt(p, 10, 64)
		if err != nil {
			return nil, false, fmt.Errorf("снимок порядка веток повреждён: %w", err)
		}
		ids = append(ids, id)
	}
	return ids, true, nil
}
