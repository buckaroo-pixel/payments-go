// Package passwordreset — одноразовые токены восстановления пароля.
// Живут только в Redis с TTL: ключ — токен из ссылки в письме, значение —
// id пользователя, на которого он выписан. Без Postgres — Redis тут
// используется ровно как сессии/кэш: данным незачем переживать
// TTL и не нужен постоянный аудиторский след (в отличие от invites.token,
// который в БД насовсем).
package passwordreset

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

// ttl — как долго ссылка из письма остаётся рабочей. Константа, а не ENV —
// то же решение, что и с лимитами в platform/httpserver: это бизнес-выбор
// про безопасность, а не параметр среды деплоя.
const ttl = 30 * time.Minute

// ErrInvalidOrExpired — токена нет в Redis: либо никогда не существовал,
// либо истёк, либо уже был погашен (Consume удаляет его сразу же).
var ErrInvalidOrExpired = errors.New("ссылка для сброса пароля недействительна или устарела")

type Service struct {
	client *redis.Client
}

func NewService(client *redis.Client) *Service {
	return &Service{client: client}
}

func keyFor(token string) string {
	return "passwordreset:" + token
}

// Issue выписывает новый одноразовый токен на данного пользователя.
func (s *Service) Issue(ctx context.Context, userID int64) (string, error) {
	token, err := randomToken()
	if err != nil {
		return "", fmt.Errorf("генерация токена сброса пароля: %w", err)
	}
	if err := s.client.Set(ctx, keyFor(token), userID, ttl).Err(); err != nil {
		return "", fmt.Errorf("сохранение токена сброса пароля: %w", err)
	}
	return token, nil
}

// Consume проверяет токен и сразу удаляет его атомарно (GETDEL) — токен
// одноразовый, повторно использовать нельзя, даже если новый пароль
// почему-то не применился (в этом случае пользователь просто запрашивает
// новую ссылку).
func (s *Service) Consume(ctx context.Context, token string) (int64, error) {
	raw, err := s.client.GetDel(ctx, keyFor(token)).Result()
	if errors.Is(err, redis.Nil) {
		return 0, ErrInvalidOrExpired
	}
	if err != nil {
		return 0, fmt.Errorf("чтение токена сброса пароля: %w", err)
	}
	userID, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("разбор userID из токена сброса пароля: %w", err)
	}
	return userID, nil
}

func randomToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
