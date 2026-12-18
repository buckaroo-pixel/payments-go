package auth

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

// terminalTicketTTL — жизнь тикета терминала: браузер сразу после выдачи
// открывает WebSocket, дольше держать незачем.
const terminalTicketTTL = 60 * time.Second

// ErrInvalidTerminalTicket — тикет неизвестен, просрочен или уже погашен.
var ErrInvalidTerminalTicket = errors.New("тикет терминала недействителен")

func terminalTicketKey(ticket string) string { return "authterminalticket:" + ticket }

// IssueTerminalTicket выпускает одноразовый тикет для открытия терминала:
// нативный WebSocket не умеет заголовок Authorization, и вместо access-токена
// в адрес (а значит, в логи nginx и историю) уходит эта короткоживущая случайная
// строка, привязанная к пользователю.
func (s *Service) IssueTerminalTicket(ctx context.Context, userID int64) (string, error) {
	ticket, err := randomToken()
	if err != nil {
		return "", err
	}
	if err := s.redis.Set(ctx, terminalTicketKey(ticket), strconv.FormatInt(userID, 10), terminalTicketTTL).Err(); err != nil {
		return "", err
	}
	return ticket, nil
}

// RedeemTerminalTicket гасит тикет (атомарно — повтор получит отказ) и
// возвращает id пользователя, которому он выдан.
func (s *Service) RedeemTerminalTicket(ctx context.Context, ticket string) (int64, error) {
	if ticket == "" {
		return 0, ErrInvalidTerminalTicket
	}
	raw, err := s.redis.GetDel(ctx, terminalTicketKey(ticket)).Result()
	if errors.Is(err, redis.Nil) {
		return 0, ErrInvalidTerminalTicket
	}
	if err != nil {
		return 0, err
	}
	userID, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return 0, ErrInvalidTerminalTicket
	}
	return userID, nil
}
