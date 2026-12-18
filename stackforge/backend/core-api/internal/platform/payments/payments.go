// Package payments — приём оплаты через внешнего платёжного провайдера. Контракт
// не завязан на конкретного провайдера: модуль заказов (internal/modules/payments)
// зависит от Provider, а не от конкретной реализации. Провайдер выбирается
// конфигурацией (PAYMENT_PROVIDER); пока он не задан, оплата выключена
// (ErrNotConfigured) и платные курсы по-прежнему открывает администратор — так же,
// как без SMTP_HOST письма только логируются (см. internal/platform/mailer).
//
// Новый провайдер — файл с реализацией Provider в этом пакете и строка в
// newProvider; вызывающий код (заказы, HTTP) не меняется.
package payments

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
)

// ErrNotConfigured — PAYMENT_PROVIDER не задан. Это не поломка: сервис работает
// без приёма оплаты, платные курсы открывает администратор.
var ErrNotConfigured = errors.New("платёжный провайдер не подключён")

// ErrBadSignature — webhook не прошёл проверку подписи провайдера.
var ErrBadSignature = errors.New("подпись webhook не совпала")

// ErrIgnoredEvent — событие провайдера не про заказ (служебное, неинтересный тип):
// webhook отвечает 200, чтобы провайдер не слал его повторно.
var ErrIgnoredEvent = errors.New("событие провайдера не относится к заказу")

// Config — общие настройки провайдера из окружения. Какие поля нужны, решает
// сам провайдер (магазин и секретный ключ — у большинства; webhook-секрет —
// у тех, кто подписывает уведомления отдельным ключом).
type Config struct {
	Provider      string // PAYMENT_PROVIDER: "" — оплата выключена; "dev" — тестовый, см. dev.go
	APIURL        string // PAYMENT_API_URL
	ShopID        string // PAYMENT_SHOP_ID
	SecretKey     string // PAYMENT_SECRET_KEY
	WebhookSecret string // PAYMENT_WEBHOOK_SECRET
}

// CheckoutRequest — что нужно провайдеру, чтобы открыть покупателю оплату.
type CheckoutRequest struct {
	OrderID       int64
	AmountRub     int
	Description   string
	ReturnURL     string // куда вернуть покупателя после оплаты
	CustomerEmail string
}

// Checkout — созданная оплата: адрес страницы оплаты и идентификатор у провайдера.
type Checkout struct {
	URL         string
	ProviderRef string
}

// EventStatus — итог оплаты в уведомлении провайдера.
type EventStatus string

const (
	StatusPaid     EventStatus = "paid"
	StatusFailed   EventStatus = "failed"
	StatusCanceled EventStatus = "canceled"
)

// Event — разобранное и проверенное уведомление провайдера об оплате.
type Event struct {
	OrderID     int64
	ProviderRef string
	Status      EventStatus
	AmountRub   int
}

// Provider — контракт платёжного провайдера.
type Provider interface {
	// Name — имя провайдера (как в PAYMENT_PROVIDER): пишется в заказ.
	Name() string
	// CreateCheckout открывает оплату заказа и возвращает адрес страницы оплаты.
	CreateCheckout(ctx context.Context, req CheckoutRequest) (Checkout, error)
	// ParseWebhook проверяет подпись уведомления и разбирает его. Неверная подпись —
	// ErrBadSignature, неинтересное событие — ErrIgnoredEvent.
	ParseWebhook(ctx context.Context, header http.Header, body []byte) (Event, error)
}

// Simulator — необязательная возможность тестового провайдера: сымитировать
// уведомление об оплате без реального платежа (для стендов без провайдера).
type Simulator interface {
	SimulateEvent(orderID int64, status EventStatus, amountRub int) Event
}

// ValidateConfig проверяет настройки при запуске: неизвестное имя провайдера —
// ошибка запуска, а не «оплата молча не работает».
func ValidateConfig(cfg Config) error {
	switch strings.ToLower(strings.TrimSpace(cfg.Provider)) {
	case "", "dev":
		return nil
	default:
		return fmt.Errorf("неизвестный PAYMENT_PROVIDER %q (поддерживается: dev)", cfg.Provider)
	}
}

// New строит провайдера по конфигурации; пустой Provider — ErrNotConfigured.
// webPublicURL — публичный адрес фронтенда (куда вести покупателя).
func New(cfg Config, webPublicURL string) (Provider, error) {
	switch strings.ToLower(strings.TrimSpace(cfg.Provider)) {
	case "":
		return nil, ErrNotConfigured
	case "dev":
		return newDev(cfg, webPublicURL), nil
	default:
		return nil, ValidateConfig(cfg)
	}
}
