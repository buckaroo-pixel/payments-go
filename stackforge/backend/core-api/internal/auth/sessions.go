package auth

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

// SessionMeta — что запоминаем об устройстве при входе: адрес и User-Agent
// (core-api за доверенным nginx, адрес — после chi RealIP).
type SessionMeta struct {
	IP        string
	UserAgent string
}

// Session — вход пользователя на одном устройстве: цепочка refresh-токенов с
// одним id. CreatedAt — момент входа, LastSeen — последнее обновление токена
// (не чаще раза в ~15 минут: access-токен живёт столько).
type Session struct {
	ID        string
	CreatedAt time.Time
	LastSeen  time.Time
	IP        string
	UserAgent string
}

// sessionIDLen — длина id сессии (hex-символы).
const sessionIDLen = 16

func sessionKey(sid string) string { return "authsession:" + sid }

// SessionIDOf — id сессии токена: часть до точки. У токенов старого формата
// (без точки, 64 hex-символа) id — первые sessionIDLen символов: ротация
// превратит такой токен в «<эти символы>.<случайная часть>», сессия сохранится.
func SessionIDOf(token string) string {
	if i := strings.IndexByte(token, '.'); i > 0 {
		return token[:i]
	}
	if len(token) > sessionIDLen {
		return token[:sessionIDLen]
	}
	return token
}

// StartSession открывает новую сессию (вход, смена пароля) и возвращает её
// первый refresh-токен; сведения об устройстве сохраняются на время жизни токена.
func (s *Service) StartSession(ctx context.Context, userID int64, meta SessionMeta) (string, error) {
	rnd, err := randomToken()
	if err != nil {
		return "", fmt.Errorf("генерация id сессии: %w", err)
	}
	sid := rnd[:sessionIDLen]
	token, err := newRefreshToken(sid)
	if err != nil {
		return "", err
	}
	if err := s.saveRefreshToken(ctx, userID, token); err != nil {
		return "", err
	}
	now := strconv.FormatInt(time.Now().Unix(), 10)
	key := sessionKey(sid)
	if err := s.redis.HSet(ctx, key, "created", now, "seen", now, "ip", meta.IP, "ua", meta.UserAgent).Err(); err != nil {
		return "", fmt.Errorf("сохранение сессии: %w", err)
	}
	s.redis.Expire(ctx, key, refreshTokenTTL)
	return token, nil
}

// touchSession обновляет «последний раз активна» и продлевает запись о сессии
// вместе с токеном. Best-effort: сбой не должен ронять обновление токена.
func (s *Service) touchSession(ctx context.Context, sid string) {
	key := sessionKey(sid)
	s.redis.HSet(ctx, key, "seen", strconv.FormatInt(time.Now().Unix(), 10))
	s.redis.Expire(ctx, key, refreshTokenTTL)
}

// liveSessionIDs — id сессий пользователя, у которых есть живой refresh-токен,
// и их токены (для отзыва).
func (s *Service) liveSessionTokens(ctx context.Context, userID int64) (map[string][]string, error) {
	tokens, err := s.redis.SMembers(ctx, userRefreshTokensKey(userID)).Result()
	if err != nil {
		return nil, fmt.Errorf("список refresh-токенов пользователя %d: %w", userID, err)
	}
	if len(tokens) == 0 {
		return map[string][]string{}, nil
	}
	pipe := s.redis.Pipeline()
	exists := make([]interface{ Val() int64 }, len(tokens))
	for i, t := range tokens {
		exists[i] = pipe.Exists(ctx, refreshTokenKey(t))
	}
	if _, err := pipe.Exec(ctx); err != nil {
		return nil, fmt.Errorf("проверка refresh-токенов пользователя %d: %w", userID, err)
	}
	bySID := make(map[string][]string)
	for i, t := range tokens {
		if exists[i].Val() == 1 {
			sid := SessionIDOf(t)
			bySID[sid] = append(bySID[sid], t)
		}
	}
	return bySID, nil
}

// ListSessions — живые сессии пользователя, свежие по активности сверху.
func (s *Service) ListSessions(ctx context.Context, userID int64) ([]Session, error) {
	bySID, err := s.liveSessionTokens(ctx, userID)
	if err != nil {
		return nil, err
	}
	sids := make([]string, 0, len(bySID))
	for sid := range bySID {
		sids = append(sids, sid)
	}
	pipe := s.redis.Pipeline()
	cmds := make([]interface{ Val() map[string]string }, len(sids))
	for i, sid := range sids {
		cmds[i] = pipe.HGetAll(ctx, sessionKey(sid))
	}
	if _, err := pipe.Exec(ctx); err != nil {
		return nil, fmt.Errorf("сведения о сессиях пользователя %d: %w", userID, err)
	}
	out := make([]Session, 0, len(sids))
	for i, sid := range sids {
		m := cmds[i].Val()
		out = append(out, Session{
			ID:        sid,
			CreatedAt: unixField(m["created"]),
			LastSeen:  unixField(m["seen"]),
			IP:        m["ip"],
			UserAgent: m["ua"],
		})
	}
	sort.Slice(out, func(a, b int) bool {
		if !out[a].LastSeen.Equal(out[b].LastSeen) {
			return out[a].LastSeen.After(out[b].LastSeen)
		}
		return out[a].ID < out[b].ID
	})
	return out, nil
}

func unixField(raw string) time.Time {
	n, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || n <= 0 {
		return time.Time{}
	}
	return time.Unix(n, 0).UTC()
}

// revokeSessionTokens гасит токены сессии и запись о ней.
func (s *Service) revokeSessionTokens(ctx context.Context, userID int64, sid string, tokens []string) error {
	keys := make([]string, 0, len(tokens)+1)
	members := make([]any, 0, len(tokens))
	for _, t := range tokens {
		keys = append(keys, refreshTokenKey(t))
		members = append(members, t)
	}
	keys = append(keys, sessionKey(sid))
	pipe := s.redis.TxPipeline()
	pipe.Del(ctx, keys...)
	pipe.SRem(ctx, userRefreshTokensKey(userID), members...)
	if _, err := pipe.Exec(ctx); err != nil {
		return fmt.Errorf("отзыв сессии %s: %w", sid, err)
	}
	return nil
}

// RevokeSession завершает одну сессию пользователя. false — такой живой
// сессии у него нет (чужой или уже завершённый id).
func (s *Service) RevokeSession(ctx context.Context, userID int64, sid string) (bool, error) {
	bySID, err := s.liveSessionTokens(ctx, userID)
	if err != nil {
		return false, err
	}
	tokens, ok := bySID[sid]
	if !ok {
		return false, nil
	}
	if err := s.revokeSessionTokens(ctx, userID, sid, tokens); err != nil {
		return false, err
	}
	return true, nil
}

// RevokeOtherSessions завершает все сессии пользователя, кроме keepSID, и
// возвращает, сколько завершено. Уже выданные access-токены завершённых
// сессий доживают свои ≤15 минут (самоподписанные).
func (s *Service) RevokeOtherSessions(ctx context.Context, userID int64, keepSID string) (int, error) {
	bySID, err := s.liveSessionTokens(ctx, userID)
	if err != nil {
		return 0, err
	}
	n := 0
	for sid, tokens := range bySID {
		if sid == keepSID {
			continue
		}
		if err := s.revokeSessionTokens(ctx, userID, sid, tokens); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}
