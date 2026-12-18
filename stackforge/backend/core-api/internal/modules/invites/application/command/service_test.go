package command

import (
	"testing"
	"time"
)

// CreateManual/CreateLink/Redeem и остальные методы Service требуют живой
// Postgres (транзакции, outbox) — недоступной в этой песочнице. resolveTTL
// не зависит от БД и разбирает содержательную бизнес-логику (дефолт/
// потолок срока действия приглашения), поэтому проверяется отдельно.

func TestResolveTTLDefaultsWhenNotSet(t *testing.T) {
	got, err := resolveTTL(0)
	if err != nil {
		t.Fatalf("resolveTTL(0) вернул ошибку: %v", err)
	}
	if got != defaultTTL {
		t.Errorf("resolveTTL(0) = %v, ожидали defaultTTL %v", got, defaultTTL)
	}
}

func TestResolveTTLDefaultsWhenNegative(t *testing.T) {
	got, err := resolveTTL(-time.Hour)
	if err != nil {
		t.Fatalf("resolveTTL(отрицательный) вернул ошибку: %v", err)
	}
	if got != defaultTTL {
		t.Errorf("resolveTTL(отрицательный) = %v, ожидали defaultTTL %v", got, defaultTTL)
	}
}

func TestResolveTTLPassesThroughValidValue(t *testing.T) {
	want := 3 * 24 * time.Hour
	got, err := resolveTTL(want)
	if err != nil {
		t.Fatalf("resolveTTL(%v) вернул ошибку: %v", want, err)
	}
	if got != want {
		t.Errorf("resolveTTL(%v) = %v, ожидали то же значение", want, got)
	}
}

func TestResolveTTLRejectsAboveMax(t *testing.T) {
	if _, err := resolveTTL(maxTTL + time.Hour); err == nil {
		t.Error("resolveTTL сверх maxTTL должен вернуть ошибку")
	}
}

func TestResolveTTLAllowsExactlyMax(t *testing.T) {
	got, err := resolveTTL(maxTTL)
	if err != nil {
		t.Fatalf("resolveTTL(maxTTL) вернул ошибку: %v", err)
	}
	if got != maxTTL {
		t.Errorf("resolveTTL(maxTTL) = %v, ожидали %v", got, maxTTL)
	}
}
