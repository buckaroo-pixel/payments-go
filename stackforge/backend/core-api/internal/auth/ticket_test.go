package auth

import (
	"errors"
	"testing"
	"time"
)

// Тикет одноразовый: первый обмен отдаёт пользователя, повтор — отказ.
func TestTerminalTicketSingleUse(t *testing.T) {
	s, _ := miniredisService(t)
	ctx := t.Context()

	ticket, err := s.IssueTerminalTicket(ctx, 7)
	if err != nil {
		t.Fatal(err)
	}
	if id, err := s.RedeemTerminalTicket(ctx, ticket); err != nil || id != 7 {
		t.Fatalf("id=%d err=%v, ожидали 7", id, err)
	}
	if _, err := s.RedeemTerminalTicket(ctx, ticket); !errors.Is(err, ErrInvalidTerminalTicket) {
		t.Fatalf("err=%v, ожидали ErrInvalidTerminalTicket", err)
	}
}

// Неизвестный, пустой и просроченный тикеты — отказ.
func TestTerminalTicketInvalid(t *testing.T) {
	s, srv := miniredisService(t)
	ctx := t.Context()

	for _, bad := range []string{"", "nope"} {
		if _, err := s.RedeemTerminalTicket(ctx, bad); !errors.Is(err, ErrInvalidTerminalTicket) {
			t.Fatalf("тикет %q: err=%v", bad, err)
		}
	}
	ticket, _ := s.IssueTerminalTicket(ctx, 7)
	srv.FastForward(terminalTicketTTL + time.Second)
	if _, err := s.RedeemTerminalTicket(ctx, ticket); !errors.Is(err, ErrInvalidTerminalTicket) {
		t.Fatalf("просроченный: err=%v", err)
	}
}
