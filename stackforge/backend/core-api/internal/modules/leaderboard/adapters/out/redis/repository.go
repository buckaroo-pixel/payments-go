// Package redis — реализация leaderboardport.Repository поверх Redis ZSET.
// Источник истины — прогресс в core.enrollments (Postgres); здесь только
// проекция для быстрого чтения топа, наполняется подписчиком на
// enrollment.ProgressUpdated, а не пишется напрямую.
package redis

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	goredis "github.com/redis/go-redis/v9"

	leaderboardport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/leaderboard/application/port"
)

type Repository struct {
	client *goredis.Client
}

func NewRepository(client *goredis.Client) *Repository {
	return &Repository{client: client}
}

var _ leaderboardport.Repository = (*Repository)(nil)

func courseKey(courseID int64) string {
	return fmt.Sprintf("leaderboard:course:%d", courseID)
}

// courseAtKey — когда (по времени события) записан прогресс каждого участника.
func courseAtKey(courseID int64) string {
	return fmt.Sprintf("leaderboard:course:%d:at", courseID)
}

// setScoreScript — ZADD абсолютного значения (не ZINCRBY — повтор события
// ничего не накапливает), и только если событие не старше уже записанного:
// ретрай брокера ставит сообщение в хвост очереди, и старый прогресс мог бы
// прийти после нового и откатить место в топе. at=0 — время неизвестно,
// пишем как есть.
var setScoreScript = goredis.NewScript(`
local prev = redis.call('HGET', KEYS[2], ARGV[1])
local at = tonumber(ARGV[3])
if at > 0 and prev and tonumber(prev) > at then
  return 0
end
redis.call('ZADD', KEYS[1], ARGV[2], ARGV[1])
if at > 0 then
  redis.call('HSET', KEYS[2], ARGV[1], ARGV[3])
end
return 1
`)

func (r *Repository) SetScore(ctx context.Context, courseID, userID int64, progress int, at time.Time) error {
	member := strconv.FormatInt(userID, 10)
	var atMicros int64
	if !at.IsZero() {
		atMicros = at.UnixMicro()
	}
	err := setScoreScript.Run(ctx, r.client, []string{courseKey(courseID), courseAtKey(courseID)}, member, progress, atMicros).Err()
	if err != nil {
		return fmt.Errorf("запись прогресса в лидерборд (course=%d, user=%d): %w", courseID, userID, err)
	}
	return nil
}

// Top возвращает до limit пар (userID, score) по убыванию прогресса.
func (r *Repository) Top(ctx context.Context, courseID int64, limit int64) ([]goredis.Z, error) {
	if limit <= 0 {
		limit = 20
	}
	rows, err := r.client.ZRevRangeWithScores(ctx, courseKey(courseID), 0, limit-1).Result()
	if err != nil {
		return nil, fmt.Errorf("топ лидерборда курса %d: %w", courseID, err)
	}
	return rows, nil
}

// RemoveUser проходит по всем курсовым ключам (SCAN, не KEYS — не блокирует
// Redis) и убирает участника из ZSET и из хэша времён. Удаление аккаунта —
// редкое событие, обхода всех курсов достаточно.
func (r *Repository) RemoveUser(ctx context.Context, userID int64) error {
	member := strconv.FormatInt(userID, 10)
	iter := r.client.Scan(ctx, 0, "leaderboard:course:*", 200).Iterator()
	for iter.Next(ctx) {
		key := iter.Val()
		var err error
		if strings.HasSuffix(key, ":at") {
			err = r.client.HDel(ctx, key, member).Err()
		} else {
			err = r.client.ZRem(ctx, key, member).Err()
		}
		if err != nil {
			return fmt.Errorf("удаление участника %d из %s: %w", userID, key, err)
		}
	}
	if err := iter.Err(); err != nil {
		return fmt.Errorf("обход лидербордов при удалении участника %d: %w", userID, err)
	}
	return nil
}
