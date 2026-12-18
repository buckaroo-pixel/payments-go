// Package auth — собственная выдача и проверка access/refresh-токенов
// core-api (без внешнего IdP). Роль хранится в core.users.role и попадает
// в access-токен при выпуске — здесь только подпись/проверка HS256 и
// чтение готовых claims, сама роль не хранится нигде, кроме БД.
package auth

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/redis/go-redis/v9"
)

// writeError — тот же формат {"error": "..."}, что и у остального API
// (см. platform/httpx.WriteJSONError); здесь свой маленький дубль, а не
// импорт httpx, чтобы не тянуть в auth лишнюю зависимость ради одной функции.
func writeError(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]string{"error": msg})
}

type contextKey string

const claimsContextKey contextKey = "auth.claims"

// accessTokenTTL/refreshTokenTTL — константы, а не ENV: то же решение, что
// и с бизнес-лимитами в platform/httpserver — это выбор про безопасность
// конкретной системы, а не параметр среды деплоя.
const (
	accessTokenTTL  = 15 * time.Minute
	refreshTokenTTL = 30 * 24 * time.Hour
)

// Claims — то, что реально нужно из access-токена.
type Claims struct {
	jwt.RegisteredClaims
	Email         string   `json:"email"`
	EmailVerified bool     `json:"email_verified"`
	Roles         []string `json:"roles"`
	// SessionID — id сессии (refresh-цепочки), в которой выпущен токен: по нему
	// список сессий помечает текущую, а «выйти на других» знает, какую оставить.
	// Пусто у токенов, выпущенных до появления сессий.
	SessionID string `json:"sid,omitempty"`
}

// HasRole проверяет наличие роли среди ролей токена.
func (c Claims) HasRole(role string) bool {
	for _, r := range c.Roles {
		if r == role {
			return true
		}
	}
	return false
}

// UserID разбирает Subject (JWT sub) обратно в int64: везде в API, кроме
// самого токена, пользователь адресуется числовым id.
func (c Claims) UserID() (int64, error) {
	id, err := strconv.ParseInt(c.Subject, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("разбор id пользователя из токена: %w", err)
	}
	return id, nil
}

// Service выпускает и проверяет собственные JWT (HS256) и владеет
// хранением refresh-токенов в Redis — тот же инстанс, что и под
// сессии/кэш/лидерборд, отдельная
// инфраструктура под это не заводится.
type Service struct {
	secret []byte
	redis  *redis.Client
}

const (
	// Issuer и Audience — iss/aud наших access-токенов: токен, подписанный
	// тем же секретом для другой цели, не должен приниматься как access.
	Issuer   = "stackforge-core-api"
	Audience = "stackforge"
)

// MinSecretLength — минимальная длина секрета подписи HS256 (размер выхода SHA-256).
const MinSecretLength = 32

func NewService(secret string, redisClient *redis.Client) *Service {
	return &Service{secret: []byte(secret), redis: redisClient}
}

// IssueAccessToken подписывает короткоживущий JWT для данного пользователя.
func (s *Service) IssueAccessToken(userID int64, email string, emailVerified bool, role string) (string, time.Time, error) {
	return s.IssueSessionAccessToken(userID, email, emailVerified, role, "")
}

// IssueSessionAccessToken — то же с id сессии в claims (sid).
func (s *Service) IssueSessionAccessToken(userID int64, email string, emailVerified bool, role, sessionID string) (string, time.Time, error) {
	now := time.Now()
	expiresAt := now.Add(accessTokenTTL)
	claims := Claims{
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    Issuer,
			Audience:  jwt.ClaimStrings{Audience},
			Subject:   strconv.FormatInt(userID, 10),
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(expiresAt),
		},
		Email:         email,
		EmailVerified: emailVerified,
		Roles:         []string{role},
		SessionID:     sessionID,
	}
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(s.secret)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("подпись access-токена: %w", err)
	}
	return token, expiresAt, nil
}

func refreshTokenKey(token string) string {
	return "authrefresh:" + token
}

// userRefreshTokensKey — множество живых refresh-токенов пользователя:
// нужно, чтобы отозвать их все разом (смена/сброс пароля). Токены,
// выпущенные до появления этого индекса, в него не попали и доживают свой
// TTL — отозвать их можно только по одному (logout).
func userRefreshTokensKey(userID int64) string {
	return "authrefresh:user:" + strconv.FormatInt(userID, 10)
}

// IssueRefreshToken — refresh-токен новой сессии без сведений об устройстве
// (см. StartSession).
func (s *Service) IssueRefreshToken(ctx context.Context, userID int64) (string, error) {
	return s.StartSession(ctx, userID, SessionMeta{})
}

// newRefreshToken собирает токен сессии sid: «sid.случайная часть». Id сессии
// живёт внутри токена, поэтому ротация сохраняет сессию без дополнительных
// ключей, а список сессий строится по индексу токенов пользователя.
func newRefreshToken(sid string) (string, error) {
	random, err := randomToken()
	if err != nil {
		return "", fmt.Errorf("генерация refresh-токена: %w", err)
	}
	return sid + "." + random, nil
}

// saveRefreshToken кладёт токен и индекс (общее для StartSession).
func (s *Service) saveRefreshToken(ctx context.Context, userID int64, token string) error {
	indexKey := userRefreshTokensKey(userID)
	_, err := s.redis.TxPipelined(ctx, func(p redis.Pipeliner) error {
		p.Set(ctx, refreshTokenKey(token), userID, refreshTokenTTL)
		p.SAdd(ctx, indexKey, token)
		// Индекс живёт не дольше самого свежего токена — погашенные и
		// истёкшие члены чистит RotateRefreshToken/RevokeUserRefreshTokens.
		p.Expire(ctx, indexKey, refreshTokenTTL)
		return nil
	})
	if err != nil {
		return fmt.Errorf("сохранение refresh-токена: %w", err)
	}
	return nil
}

// ErrInvalidRefreshToken — токена нет в Redis: не существовал, истёк или
// уже был погашен предыдущим обновлением и окно повтора прошло (ротация —
// см. RotateRefreshToken).
var ErrInvalidRefreshToken = errors.New("refresh-токен недействителен или истёк")

// refreshGraceTTL — сколько после ротации погашенный refresh-токен ещё
// отдаёт тот же новый токен (см. RotateRefreshToken). Auth.js обновляет
// токен из обработчика каждого серверного запроса, и на границе истечения
// access-токена несколько параллельных запросов страницы приходят с одним
// и тем же refresh-токеном: без окна первый гасит его, остальные получают
// отказ и сессия вылетает на вход. Цена окна — украденный токен в эти
// секунды даёт ту же новую пару (обычная практика «reuse interval»).
const refreshGraceTTL = 30 * time.Second

func refreshGraceKey(token string) string {
	return "authrefresh:grace:" + token
}

// rotateScript — атомарная ротация: живой токен гасится, кандидат ARGV[1]
// становится новым токеном пользователя, а погашенный на refreshGraceTTL
// запоминает, во что он превратился. Повторное предъявление погашенного в
// окне отдаёт тот же новый токен, если тот ещё жив (не отозван сменой
// пароля или выходом). Ключи пользователя собираются внутри скрипта — один
// экземпляр Redis, без кластера.
var rotateScript = redis.NewScript(`
local uid = redis.call('GET', KEYS[1])
if uid then
  redis.call('DEL', KEYS[1])
  local index = 'authrefresh:user:' .. uid
  redis.call('SET', 'authrefresh:' .. ARGV[1], uid, 'PX', ARGV[2])
  redis.call('SREM', index, ARGV[4])
  redis.call('SADD', index, ARGV[1])
  redis.call('PEXPIRE', index, ARGV[2])
  redis.call('SET', KEYS[2], uid .. ':' .. ARGV[1], 'PX', ARGV[3])
  return {uid, ARGV[1]}
end
local prev = redis.call('GET', KEYS[2])
if prev then
  local sep = string.find(prev, ':', 1, true)
  local puid = string.sub(prev, 1, sep - 1)
  local ptok = string.sub(prev, sep + 1)
  if redis.call('EXISTS', 'authrefresh:' .. ptok) == 1 then
    return {puid, ptok}
  end
end
return false
`)

// RotateRefreshToken гасит refresh-токен и выдаёт вместо него новый —
// токен одноразовый (гасится атомарно в Redis), но повтор того же токена в
// течение refreshGraceTTL (параллельные запросы одной сессии, повтор после
// обрыва ответа) получает тот же новый токен, а не отказ.
func (s *Service) RotateRefreshToken(ctx context.Context, token string) (userID int64, newToken string, err error) {
	// Новый токен остаётся в той же сессии: id сессии берётся из старого.
	candidate, err := newRefreshToken(SessionIDOf(token))
	if err != nil {
		return 0, "", err
	}
	res, err := rotateScript.Run(ctx, s.redis,
		[]string{refreshTokenKey(token), refreshGraceKey(token)},
		candidate, refreshTokenTTL.Milliseconds(), refreshGraceTTL.Milliseconds(), token,
	).StringSlice()
	if errors.Is(err, redis.Nil) {
		return 0, "", ErrInvalidRefreshToken
	}
	if err != nil {
		return 0, "", fmt.Errorf("ротация refresh-токена: %w", err)
	}
	if len(res) != 2 {
		return 0, "", ErrInvalidRefreshToken
	}
	userID, err = strconv.ParseInt(res[0], 10, 64)
	if err != nil {
		return 0, "", fmt.Errorf("разбор userID из refresh-токена: %w", err)
	}
	s.touchSession(ctx, SessionIDOf(res[1]))
	return userID, res[1], nil
}

// RevokeUserRefreshTokens отзывает все refresh-токены пользователя —
// после смены или сброса пароля остальные сессии (другие браузеры,
// украденный токен) при следующем обновлении access-токена вылетают на
// вход. Уже выданные access-токены доживают свои ≤15 минут: они
// самоподписанные и не проверяются по Redis.
func (s *Service) RevokeUserRefreshTokens(ctx context.Context, userID int64) error {
	indexKey := userRefreshTokensKey(userID)
	tokens, err := s.redis.SMembers(ctx, indexKey).Result()
	if err != nil {
		return fmt.Errorf("список refresh-токенов пользователя %d: %w", userID, err)
	}
	keys := make([]string, 0, 2*len(tokens)+1)
	for _, t := range tokens {
		keys = append(keys, refreshTokenKey(t), sessionKey(SessionIDOf(t)))
	}
	keys = append(keys, indexKey)
	if err := s.redis.Del(ctx, keys...).Err(); err != nil {
		return fmt.Errorf("отзыв refresh-токенов пользователя %d: %w", userID, err)
	}
	return nil
}

// RevokeRefreshToken — для logout: разлогин должен инвалидировать refresh-
// токен сразу, а не просто "забыть" его на клиенте (клиентская часть и так
// не хранит его нигде, кроме сессии NextAuth, но токен без этого остаётся
// рабочим до истечения TTL).
func (s *Service) RevokeRefreshToken(ctx context.Context, token string) error {
	if err := s.redis.Del(ctx, refreshTokenKey(token)).Err(); err != nil {
		return fmt.Errorf("отзыв refresh-токена: %w", err)
	}
	return nil
}

func randomToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// blockedTTL — как долго помнить блокировку в Redis: дольше жизни любого
// выданного access-токена (дальше вход и refresh закрывает проверка в БД).
const blockedTTL = accessTokenTTL + time.Minute

func blockedKey(userID int64) string {
	return fmt.Sprintf("authblocked:%d", userID)
}

// MarkBlocked запоминает блокировку аккаунта: Middleware отвечает 403 на
// любой уже выданный access-токен этого пользователя сразу, не дожидаясь
// его истечения (≤15 минут). Без обращения к Postgres на каждый запрос.
func (s *Service) MarkBlocked(ctx context.Context, userID int64) error {
	if err := s.redis.Set(ctx, blockedKey(userID), "1", blockedTTL).Err(); err != nil {
		return fmt.Errorf("отметка блокировки пользователя %d: %w", userID, err)
	}
	return nil
}

// ClearBlocked снимает отметку блокировки (разблокировка).
func (s *Service) ClearBlocked(ctx context.Context, userID int64) error {
	if err := s.redis.Del(ctx, blockedKey(userID)).Err(); err != nil {
		return fmt.Errorf("снятие блокировки пользователя %d: %w", userID, err)
	}
	return nil
}

// isBlocked — есть ли отметка блокировки. Сбой Redis не должен ронять все
// запросы платформы: тогда считаем «не заблокирован» (вход и refresh всё
// равно проверяют БД).
func (s *Service) isBlocked(ctx context.Context, userID int64) bool {
	if s.redis == nil {
		return false
	}
	n, err := s.redis.Exists(ctx, blockedKey(userID)).Result()
	if err != nil {
		log.Printf("проверка блокировки пользователя %d: %v", userID, err)
		return false
	}
	return n > 0
}

// Middleware требует валидный Bearer-токен и кладёт Claims в контекст запроса.
// Заблокированному администратором пользователю — 403 сразу, даже с ещё не
// истёкшим access-токеном.
func (s *Service) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header := r.Header.Get("Authorization")
		rawToken, ok := strings.CutPrefix(header, "Bearer ")
		if !ok || rawToken == "" {
			writeError(w, http.StatusUnauthorized, "отсутствует Bearer-токен")
			return
		}

		claims, err := s.VerifyToken(r.Context(), rawToken)
		if err != nil {
			writeError(w, http.StatusUnauthorized, "невалидный токен: "+err.Error())
			return
		}

		if id, err := claims.UserID(); err == nil && s.isBlocked(r.Context(), id) {
			writeError(w, http.StatusForbidden, "аккаунт заблокирован администратором")
			return
		}

		ctx := context.WithValue(r.Context(), claimsContextKey, claims)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// VerifyToken проверяет "сырой" токен вне заголовка Authorization — нужен
// местам, куда токен приходит иначе (например, terminal-proxy передаёт его
// query-параметром при резолве сессии песочницы, потому что браузерный
// WebSocket API не умеет проставлять свои заголовки при апгрейде соединения).
// ctx не используется для верификации (подпись/срок проверяются локально,
// без сетевых вызовов) — оставлен в сигнатуре ради единообразия с остальным
// API пакета и на случай будущей проверки отзыва access-токенов.
func (s *Service) VerifyToken(_ context.Context, rawToken string) (Claims, error) {
	var claims Claims
	token, err := jwt.ParseWithClaims(rawToken, &claims, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("неожиданный метод подписи: %v", t.Method)
		}
		return s.secret, nil
	}, jwt.WithValidMethods([]string{"HS256"}), jwt.WithIssuer(Issuer), jwt.WithAudience(Audience), jwt.WithExpirationRequired())
	if err != nil {
		return Claims{}, err
	}
	if !token.Valid {
		return Claims{}, errors.New("токен невалиден")
	}
	return claims, nil
}

// ClaimsFromContext достаёт claims, положенные Middleware.
func ClaimsFromContext(ctx context.Context) (Claims, bool) {
	claims, ok := ctx.Value(claimsContextKey).(Claims)
	return claims, ok
}

// ErrNoClaims — в контексте запроса нет claims: Middleware не отработал
// (маршрут вне authSvc.Middleware) или вызван не из HTTP-хендлера.
var ErrNoClaims = errors.New("нет claims в контексте")

// CurrentUserID — id текущего пользователя (JWT sub) из контекста запроса.
// Общий хелпер для всех HTTP-адаптеров модулей: каждому, кто работает
// "от имени текущего пользователя", нужен ровно этот разбор.
func CurrentUserID(ctx context.Context) (int64, error) {
	claims, ok := ClaimsFromContext(ctx)
	if !ok {
		return 0, ErrNoClaims
	}
	return claims.UserID()
}

// RequireRole возвращает middleware, пропускающее только запросы с данной ролью.
func RequireRole(role string) func(http.Handler) http.Handler {
	return RequireAnyRole(role)
}

// RequireAnyRole возвращает middleware, пропускающее запросы хотя бы с одной
// из перечисленных ролей (например, teacher ИЛИ admin).
func RequireAnyRole(roles ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			claims, ok := ClaimsFromContext(r.Context())
			if !ok {
				writeError(w, http.StatusForbidden, "недостаточно прав")
				return
			}
			for _, role := range roles {
				if claims.HasRole(role) {
					next.ServeHTTP(w, r)
					return
				}
			}
			writeError(w, http.StatusForbidden, "недостаточно прав")
		})
	}
}
