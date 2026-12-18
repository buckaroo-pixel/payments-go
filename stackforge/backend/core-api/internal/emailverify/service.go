// Package emailverify — одноразовые токены подтверждения почты. Устроен
// так же, как internal/passwordreset: ключ в Redis — токен из ссылки в
// письме, значение — id пользователя, TTL вместо постоянной записи в БД.
// Итог подтверждения (core.users.email_verified) пишет модуль users.
package emailverify

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

// ttl — сколько живёт ссылка из письма. Дольше, чем у сброса пароля:
// подтверждение почты не даёт доступа к аккаунту, а письмо могут открыть
// не сразу. Константа, а не ENV — бизнес-выбор, не параметр среды.
const ttl = 24 * time.Hour

// ErrInvalidOrExpired — токена нет в Redis: не существовал, истёк или уже
// был погашен (Consume удаляет его сразу же).
var ErrInvalidOrExpired = errors.New("ссылка подтверждения почты недействительна или устарела")

type Service struct {
	client *redis.Client
}

func NewService(client *redis.Client) *Service {
	return &Service{client: client}
}

func keyFor(token string) string {
	return "emailverify:" + token
}

// Issue выписывает новый одноразовый токен на пользователя. Прежние токены
// не гасятся — рабочей остаётся любая из недавних ссылок, пока не истечёт.
func (s *Service) Issue(ctx context.Context, userID int64) (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("генерация токена подтверждения почты: %w", err)
	}
	token := hex.EncodeToString(b)
	if err := s.client.Set(ctx, keyFor(token), userID, ttl).Err(); err != nil {
		return "", fmt.Errorf("сохранение токена подтверждения почты: %w", err)
	}
	return token, nil
}

// Consume атомарно читает и удаляет токен (GETDEL) — ссылка одноразовая.
func (s *Service) Consume(ctx context.Context, token string) (int64, error) {
	raw, err := s.client.GetDel(ctx, keyFor(token)).Result()
	if errors.Is(err, redis.Nil) {
		return 0, ErrInvalidOrExpired
	}
	if err != nil {
		return 0, fmt.Errorf("чтение токена подтверждения почты: %w", err)
	}
	userID, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("разбор userID из токена подтверждения почты: %w", err)
	}
	return userID, nil
}
