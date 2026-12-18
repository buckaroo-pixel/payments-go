// Package domain — агрегат Order: покупка платформенного курса. Заказ создаётся
// открытым (pending) вместе со страницей оплаты у провайдера и закрывается ровно
// один раз: оплатой, отказом или отменой.
package domain

import (
	"time"

	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
)

type Status string

const (
	StatusPending  Status = "pending"
	StatusPaid     Status = "paid"
	StatusFailed   Status = "failed"
	StatusCanceled Status = "canceled"
)

// Order — заказ. Сумма фиксируется при создании: цену курса позже могут
// поменять, а оплачивается то, что покупатель увидел.
type Order struct {
	id          int64
	userID      int64 // 0 — аккаунт покупателя удалён
	courseID    int64
	amountRub   int
	status      Status
	provider    string
	providerRef string
	checkoutURL string
	createdAt   time.Time
	updatedAt   time.Time
	paidAt      *time.Time
}

// NewOrder создаёт открытый заказ на платный курс.
func NewOrder(userID, courseID int64, amountRub int, provider string) (*Order, error) {
	if userID <= 0 || courseID <= 0 {
		return nil, apperr.Invalid("не указан покупатель или курс")
	}
	if amountRub <= 0 {
		return nil, apperr.Invalid("заказ можно создать только на платный курс")
	}
	if provider == "" {
		return nil, apperr.Invalid("не указан платёжный провайдер")
	}
	return &Order{userID: userID, courseID: courseID, amountRub: amountRub, status: StatusPending, provider: provider}, nil
}

// Hydrate реконструирует заказ из хранилища.
func Hydrate(id, userID, courseID int64, amountRub int, status Status, provider, providerRef, checkoutURL string, createdAt, updatedAt time.Time, paidAt *time.Time) *Order {
	return &Order{
		id: id, userID: userID, courseID: courseID, amountRub: amountRub, status: status, provider: provider,
		providerRef: providerRef, checkoutURL: checkoutURL, createdAt: createdAt, updatedAt: updatedAt, paidAt: paidAt,
	}
}

// MarkPersisted — вызывает адаптер хранения после вставки.
func (o *Order) MarkPersisted(id int64, createdAt, updatedAt time.Time) {
	o.id, o.createdAt, o.updatedAt = id, createdAt, updatedAt
}

// SetCheckout запоминает страницу оплаты у провайдера.
func (o *Order) SetCheckout(url, ref string) { o.checkoutURL, o.providerRef = url, ref }

func (o *Order) ID() int64            { return o.id }
func (o *Order) UserID() int64        { return o.userID }
func (o *Order) CourseID() int64      { return o.courseID }
func (o *Order) AmountRub() int       { return o.amountRub }
func (o *Order) Status() Status       { return o.status }
func (o *Order) Provider() string     { return o.provider }
func (o *Order) ProviderRef() string  { return o.providerRef }
func (o *Order) CheckoutURL() string  { return o.checkoutURL }
func (o *Order) CreatedAt() time.Time { return o.createdAt }
func (o *Order) PaidAt() *time.Time   { return o.paidAt }

// OrderPaid — публикуется при оплате: по нему можно строить уведомления, выручку,
// отправку в CRM, не трогая сам приём платежей.
type OrderPaid struct {
	OrderID   int64
	UserID    int64
	CourseID  int64
	AmountRub int
}

func (OrderPaid) Name() string { return "orders.OrderPaid" }

// Filter — отбор заказов для экрана администратора; нулевое значение поля — «любой».
type Filter struct {
	Status   Status
	UserID   int64
	CourseID int64
	OrderID  int64
}

// StatusSummary — число заказов и сумма по одному статусу.
type StatusSummary struct {
	Count     int
	AmountRub int64
}

// Summary — заказы по статусам; выручка — сумма оплаченных (Paid.AmountRub).
type Summary map[Status]StatusSummary

// ValidStatus — известный статус (для параметра фильтра).
func ValidStatus(s string) bool {
	switch Status(s) {
	case StatusPending, StatusPaid, StatusFailed, StatusCanceled:
		return true
	}
	return false
}

// CanConfirmManually — заказ можно подтвердить вручную: оплата пришла мимо платформы
// (перевод, сбойный webhook). Уже оплаченный подтверждать незачем.
func (o *Order) CanConfirmManually() bool { return o.status != StatusPaid }
