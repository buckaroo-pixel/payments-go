package auth

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"log"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	// LoginDelayBase — пауза после первой неудачи; каждая следующая вдвое
	// длиннее (1, 2, 4, 8 … секунд).
	LoginDelayBase = time.Second
	// LoginDelayMax — потолок паузы: подбор одного аккаунта ограничен ~4
	// попытками в час, а настоящий владелец не ждёт дольше этого.
	LoginDelayMax = 15 * time.Minute
	// LoginFailureMemory — сколько счётчик неудач помнится после последней:
	// без новых ошибок за это время пауза начинается заново с базовой.
	LoginFailureMemory = time.Hour
)

// loginFailureScript: засчитывает неудачу, продлевает память счётчика и
// ставит паузу base·2^(n-1), не больше max. Возвращает паузу в мс. Степень
// ограничена, чтобы 2^n не переполнял число при тысячах неудач.
var loginFailureScript = redis.NewScript(`
local count = redis.call("INCR", KEYS[1])
redis.call("EXPIRE", KEYS[1], ARGV[1])
local exp = count - 1
if exp > 30 then exp = 30 end
local delay = tonumber(ARGV[2]) * (2 ^ exp)
if delay > tonumber(ARGV[3]) then delay = tonumber(ARGV[3]) end
delay = math.floor(delay)
redis.call("SET", KEYS[2], count, "PX", delay)
return delay
`)

// loginKeys — ключи счётчика неудач и паузы по логину (без регистра, хешем:
// длина и содержимое логина из запроса не должны раздувать и засорять Redis).
func loginKeys(login string) (failures, pause string) {
	sum := sha256.Sum256([]byte(strings.ToLower(strings.TrimSpace(login))))
	id := hex.EncodeToString(sum[:16])
	return "authloginfail:" + id, "authloginpause:" + id
}

// LoginRetryAfter — сколько ещё нельзя пробовать войти в этот аккаунт (0 —
// можно). Лимит по IP не защищает от распределённого перебора пароля одного
// аккаунта, эта пауза — по аккаунту независимо от адреса. Цена — чужой может
// навести паузу (до LoginDelayMax) на вход в аккаунт; принято сознательно.
// Попытки во время паузы не засчитываются — спамом её не нарастить. При сбое
// Redis — fail-open, как у лимитера.
func (s *Service) LoginRetryAfter(ctx context.Context, login string) time.Duration {
	_, pause := loginKeys(login)
	ttl, err := s.redis.PTTL(ctx, pause).Result()
	if err != nil {
		log.Printf("пауза после неудачных входов недоступна: %v", err)
		return 0
	}
	if ttl <= 0 { // -2 — ключа нет, -1 — без срока (не наш случай)
		return 0
	}
	return ttl
}

// RecordLoginFailure засчитывает неудачный вход (неверный пароль или
// несуществующий логин — ответ одинаковый, счётчик тоже) и включает паузу,
// удваивающуюся с каждой следующей неудачей.
func (s *Service) RecordLoginFailure(ctx context.Context, login string) {
	failures, pause := loginKeys(login)
	err := loginFailureScript.Run(ctx, s.redis, []string{failures, pause},
		int(LoginFailureMemory.Seconds()), LoginDelayBase.Milliseconds(), LoginDelayMax.Milliseconds()).Err()
	if err != nil {
		log.Printf("счётчик неудачных входов недоступен: %v", err)
	}
}

// ResetLoginFailures сбрасывает счётчик и паузу после успешного входа.
func (s *Service) ResetLoginFailures(ctx context.Context, login string) {
	failures, pause := loginKeys(login)
	if err := s.redis.Del(ctx, failures, pause).Err(); err != nil {
		log.Printf("сброс счётчика неудачных входов: %v", err)
	}
}
