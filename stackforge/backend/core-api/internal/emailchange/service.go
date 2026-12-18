// Package emailchange — одноразовые токены смены почты. Устроен как
// internal/emailverify, но токен несёт ещё и новый адрес: ссылку получает
// именно он, и пока по ней не перешли, почта аккаунта прежняя. Итог (UPDATE
// core.users.email) пишет модуль users.
package emailchange

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

// ttl — сколько живёт ссылка из письма.
const ttl = 24 * time.Hour

// ErrInvalidOrExpired — токена нет в Redis: не существовал, истёк, погашен или
// заменён более новым запросом смены.
var ErrInvalidOrExpired = errors.New("ссылка подтверждения смены почты недействительна или устарела")

type Service struct {
	client *redis.Client
}

func NewService(client *redis.Client) *Service {
	return &Service{client: client}
}

type payload struct {
	UserID   int64  `json:"user_id"`
	NewEmail string `json:"new_email"`
}

func tokenKey(token string) string   { return "emailchange:" + token }
func pendingKey(userID int64) string { return "emailchange:user:" + strconv.FormatInt(userID, 10) }

// Issue выписывает токен на смену почты пользователя на newEmail. Прежний
// ожидающий запрос этого пользователя гасится: актуален только последний.
func (s *Service) Issue(ctx context.Context, userID int64, newEmail string) (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("генерация токена смены почты: %w", err)
	}
	token := hex.EncodeToString(b)
	raw, err := json.Marshal(payload{UserID: userID, NewEmail: newEmail})
	if err != nil {
		return "", err
	}
	if old, err := s.client.Get(ctx, pendingKey(userID)).Result(); err == nil {
		s.client.Del(ctx, tokenKey(old))
	}
	_, err = s.client.TxPipelined(ctx, func(p redis.Pipeliner) error {
		p.Set(ctx, tokenKey(token), raw, ttl)
		p.Set(ctx, pendingKey(userID), token, ttl)
		return nil
	})
	if err != nil {
		return "", fmt.Errorf("сохранение токена смены почты: %w", err)
	}
	return token, nil
}

// Consume атомарно читает и удаляет токен (GETDEL) — ссылка одноразовая.
func (s *Service) Consume(ctx context.Context, token string) (userID int64, newEmail string, err error) {
	raw, err := s.client.GetDel(ctx, tokenKey(token)).Result()
	if errors.Is(err, redis.Nil) {
		return 0, "", ErrInvalidOrExpired
	}
	if err != nil {
		return 0, "", fmt.Errorf("чтение токена смены почты: %w", err)
	}
	var p payload
	if err := json.Unmarshal([]byte(raw), &p); err != nil {
		return 0, "", fmt.Errorf("разбор токена смены почты: %w", err)
	}
	s.client.Del(ctx, pendingKey(p.UserID))
	return p.UserID, p.NewEmail, nil
}

// Pending — адрес, смена на который ждёт подтверждения (для настроек).
func (s *Service) Pending(ctx context.Context, userID int64) (string, bool, error) {
	token, err := s.client.Get(ctx, pendingKey(userID)).Result()
	if errors.Is(err, redis.Nil) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("ожидающая смена почты пользователя %d: %w", userID, err)
	}
	raw, err := s.client.Get(ctx, tokenKey(token)).Result()
	if errors.Is(err, redis.Nil) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("токен смены почты пользователя %d: %w", userID, err)
	}
	var p payload
	if err := json.Unmarshal([]byte(raw), &p); err != nil {
		return "", false, fmt.Errorf("разбор токена смены почты: %w", err)
	}
	return p.NewEmail, true, nil
}

// Cancel отменяет ожидающую смену: ссылка из письма перестаёт работать.
func (s *Service) Cancel(ctx context.Context, userID int64) error {
	token, err := s.client.Get(ctx, pendingKey(userID)).Result()
	if errors.Is(err, redis.Nil) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("отмена смены почты пользователя %d: %w", userID, err)
	}
	if err := s.client.Del(ctx, tokenKey(token), pendingKey(userID)).Err(); err != nil {
		return fmt.Errorf("отмена смены почты пользователя %d: %w", userID, err)
	}
	return nil
}
