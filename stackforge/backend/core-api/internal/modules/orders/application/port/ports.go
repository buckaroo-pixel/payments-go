// Package port — интерфейсы application-слоя orders.
package port

import (
	"context"
	"time"

	ordersdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/orders/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/event"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/payments"
)

// Repository — порт хранения заказов.
type Repository interface {
	Create(ctx context.Context, q db.Querier, o *ordersdomain.Order) error
	FindByID(ctx context.Context, id int64) (*ordersdomain.Order, error)
	// LockPurchase берёт блокировку на пару (пользователь, курс) до конца
	// транзакции: два одновременных нажатия «Купить» идут по очереди.
	LockPurchase(ctx context.Context, q db.Querier, userID, courseID int64) error
	// FindOpen — открытый заказ пользователя по курсу, созданный не раньше since.
	FindOpen(ctx context.Context, q db.Querier, userID, courseID int64, since time.Time) (*ordersdomain.Order, error)
	// SetCheckout сохраняет страницу оплаты у провайдера.
	SetCheckout(ctx context.Context, q db.Querier, id int64, url, ref string) error
	// Transition переводит заказ из from в to (CAS): false, если заказ уже не в
	// состоянии from (его закрыл параллельный webhook). providerRef, если задан,
	// записывается.
	Transition(ctx context.Context, q db.Querier, id int64, from, to ordersdomain.Status, providerRef string) (bool, error)
	// LatestByUserCourse — последний заказ пользователя по курсу (nil — нет).
	LatestByUserCourse(ctx context.Context, userID, courseID int64) (*ordersdomain.Order, error)
	// List — страница заказов под фильтром, новые сверху (keyset по id), и число
	// заказов под фильтром целиком.
	List(ctx context.Context, f ordersdomain.Filter, cursor int64, limit int) ([]*ordersdomain.Order, int, error)
	// Summary — заказы и выручка по статусам за всё время.
	Summary(ctx context.Context) (ordersdomain.Summary, error)
}

// Gateway — платёжный провайдер (internal/platform/payments); nil-значение
// интерфейса означает «оплата не подключена».
type Gateway = payments.Provider

// Course — то, что orders знает о курсе: можно ли его купить и за сколько.
type Course struct {
	Title    string
	Platform bool
	Live     bool
	PriceRub int
}

type CourseReader interface {
	Get(ctx context.Context, id int64) (*Course, error)
}

// Enroller — запись покупателя на курс (идемпотентна).
type Enroller interface {
	Enroll(ctx context.Context, userID, courseID int64) error
	Enrolled(ctx context.Context, userID, courseID int64) (bool, error)
}

// UserReader — почта покупателя для провайдера (чек).
type UserReader interface {
	Email(ctx context.Context, userID int64) (string, error)
}

// EventPublisher — публикация доменных событий через outbox.
type EventPublisher interface {
	Publish(ctx context.Context, q db.Querier, e event.Event) error
}
