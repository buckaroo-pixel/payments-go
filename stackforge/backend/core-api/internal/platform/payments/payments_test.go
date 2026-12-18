package payments

import (
	"context"
	"errors"
	"net/http"
	"testing"
)

// Пустая конфигурация — оплата выключена (как без SMTP_HOST), неизвестное имя —
// ошибка запуска, dev — рабочий тестовый провайдер.
func TestNewAndValidate(t *testing.T) {
	if _, err := New(Config{}, "http://web"); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("пустой провайдер: %v, ожидали ErrNotConfigured", err)
	}
	if err := ValidateConfig(Config{Provider: "nonsense"}); err == nil {
		t.Fatal("неизвестный провайдер должен быть ошибкой запуска")
	}
	p, err := New(Config{Provider: "DEV", WebhookSecret: "s"}, "https://site.example/")
	if err != nil || p.Name() != "dev" {
		t.Fatalf("dev: %v, %v", p, err)
	}
	co, err := p.CreateCheckout(context.Background(), CheckoutRequest{OrderID: 7})
	if err != nil || co.URL != "https://site.example/pay/dev?order=7" || co.ProviderRef != "dev-7" {
		t.Fatalf("checkout: %+v, %v", co, err)
	}
}

// Webhook dev-провайдера принимается только с верной подписью; мусор и чужие
// статусы — «не про заказ».
func TestDevWebhookSignature(t *testing.T) {
	p, _ := New(Config{Provider: "dev", WebhookSecret: "secret"}, "http://web")
	dev := p.(*devProvider)
	body := []byte(`{"order_id":5,"status":"paid","amount_rub":4900}`)

	ok := http.Header{"X-Signature": []string{dev.Sign(body)}}
	ev, err := p.ParseWebhook(context.Background(), ok, body)
	if err != nil || ev.OrderID != 5 || ev.Status != StatusPaid || ev.AmountRub != 4900 || ev.ProviderRef != "dev-5" {
		t.Fatalf("верная подпись: %+v, %v", ev, err)
	}
	if _, err := p.ParseWebhook(context.Background(), http.Header{"X-Signature": []string{"00"}}, body); !errors.Is(err, ErrBadSignature) {
		t.Fatalf("неверная подпись: %v", err)
	}
	if _, err := p.ParseWebhook(context.Background(), http.Header{}, body); !errors.Is(err, ErrBadSignature) {
		t.Fatalf("без подписи: %v", err)
	}
	other := []byte(`{"order_id":5,"status":"refunded"}`)
	if _, err := p.ParseWebhook(context.Background(), http.Header{"X-Signature": []string{dev.Sign(other)}}, other); !errors.Is(err, ErrIgnoredEvent) {
		t.Fatalf("чужой статус: %v", err)
	}
	// Без секрета подпись проверить нечем — всё отклоняется.
	nosecret, _ := New(Config{Provider: "dev"}, "http://web")
	if _, err := nosecret.ParseWebhook(context.Background(), ok, body); !errors.Is(err, ErrBadSignature) {
		t.Fatalf("без секрета: %v", err)
	}
}
