package payments

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
)

// devProvider — ТЕСТОВЫЙ провайдер без реальных денег: для стендов и разработки,
// где настоящего эквайринга нет. Страница оплаты — наш собственный экран
// «Тестовая оплата» (/pay/dev), где одна кнопка присылает «успешную оплату».
// Webhook подписывается HMAC-SHA256 (PAYMENT_WEBHOOK_SECRET, заголовок
// X-Signature) — как у настоящих провайдеров, поэтому тем же путём можно
// отправить уведомление вручную (curl).
//
// НЕ ВКЛЮЧАТЬ в проде: любой, кто нажмёт кнопку, получит платный курс бесплатно.
type devProvider struct {
	secret string
	webURL string
}

func newDev(cfg Config, webPublicURL string) *devProvider {
	return &devProvider{secret: cfg.WebhookSecret, webURL: strings.TrimRight(webPublicURL, "/")}
}

func (p *devProvider) Name() string { return "dev" }

func (p *devProvider) CreateCheckout(_ context.Context, req CheckoutRequest) (Checkout, error) {
	ref := fmt.Sprintf("dev-%d", req.OrderID)
	return Checkout{URL: fmt.Sprintf("%s/pay/dev?order=%d", p.webURL, req.OrderID), ProviderRef: ref}, nil
}

// devWebhook — тело уведомления dev-провайдера.
type devWebhook struct {
	OrderID   int64       `json:"order_id"`
	Status    EventStatus `json:"status"`
	AmountRub int         `json:"amount_rub"`
}

// Sign — подпись тела webhook (HMAC-SHA256, hex).
func (p *devProvider) Sign(body []byte) string {
	m := hmac.New(sha256.New, []byte(p.secret))
	m.Write(body)
	return hex.EncodeToString(m.Sum(nil))
}

func (p *devProvider) ParseWebhook(_ context.Context, header http.Header, body []byte) (Event, error) {
	got := header.Get("X-Signature")
	if p.secret == "" || !hmac.Equal([]byte(got), []byte(p.Sign(body))) {
		return Event{}, ErrBadSignature
	}
	var w devWebhook
	if err := json.Unmarshal(body, &w); err != nil || w.OrderID == 0 {
		return Event{}, ErrIgnoredEvent
	}
	switch w.Status {
	case StatusPaid, StatusFailed, StatusCanceled:
	default:
		return Event{}, ErrIgnoredEvent
	}
	return Event{OrderID: w.OrderID, ProviderRef: fmt.Sprintf("dev-%d", w.OrderID), Status: w.Status, AmountRub: w.AmountRub}, nil
}

// SimulateEvent — уведомление «как от провайдера» без подписи и HTTP (Simulator).
func (p *devProvider) SimulateEvent(orderID int64, status EventStatus, amountRub int) Event {
	return Event{OrderID: orderID, ProviderRef: fmt.Sprintf("dev-%d", orderID), Status: status, AmountRub: amountRub}
}

var (
	_ Provider  = (*devProvider)(nil)
	_ Simulator = (*devProvider)(nil)
)
