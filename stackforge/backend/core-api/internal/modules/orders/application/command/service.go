// Package command — операции orders, которые меняют состояние.
package command

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	ordersport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/orders/application/port"
	ordersdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/orders/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/payments"
)

// openOrderTTL — сколько открытый заказ считается «той же покупкой»: повторное
// нажатие «Купить» в это окно возвращает ту же страницу оплаты, а не плодит заказы.
const openOrderTTL = 30 * time.Minute

type Service struct {
	repo      ordersport.Repository
	tx        db.Transactor
	publisher ordersport.EventPublisher
	gateway   ordersport.Gateway // nil — оплата не подключена
	courses   ordersport.CourseReader
	enroller  ordersport.Enroller
	users     ordersport.UserReader
	webURL    string
}

func NewService(repo ordersport.Repository, tx db.Transactor, publisher ordersport.EventPublisher, gateway ordersport.Gateway,
	courses ordersport.CourseReader, enroller ordersport.Enroller, users ordersport.UserReader, webPublicURL string) *Service {
	return &Service{repo: repo, tx: tx, publisher: publisher, gateway: gateway, courses: courses, enroller: enroller, users: users, webURL: webPublicURL}
}

// Enabled — подключён ли приём оплаты.
func (s *Service) Enabled() bool { return s.gateway != nil }

// Purchase открывает оплату платного платформенного курса и возвращает заказ со
// страницей оплаты. Повтор в течение openOrderTTL возвращает тот же заказ (под
// блокировкой на пару пользователь–курс). Покупателя после оплаты записывает
// webhook провайдера (HandleEvent), а не этот метод.
func (s *Service) Purchase(ctx context.Context, userID, courseID int64) (*ordersdomain.Order, error) {
	if s.gateway == nil {
		return nil, apperr.Unavailable("приём оплаты не подключён: доступ к платному курсу выдаёт администратор")
	}
	course, err := s.courses.Get(ctx, courseID)
	if err != nil {
		return nil, err
	}
	switch {
	case !course.Platform:
		return nil, apperr.Invalid("курс вуза не продаётся: на него записывает преподаватель")
	case !course.Live:
		return nil, apperr.Invalid("курс закрыт для новых записей")
	case course.PriceRub <= 0:
		return nil, apperr.Invalid("курс бесплатный: запишитесь на него без оплаты")
	}
	if enrolled, err := s.enroller.Enrolled(ctx, userID, courseID); err != nil {
		return nil, err
	} else if enrolled {
		return nil, apperr.Conflict("у вас уже есть доступ к курсу")
	}
	email, err := s.users.Email(ctx, userID)
	if err != nil {
		return nil, err
	}

	var order *ordersdomain.Order
	err = s.tx.WithinTx(ctx, func(q db.Querier) error {
		if err := s.repo.LockPurchase(ctx, q, userID, courseID); err != nil {
			return err
		}
		open, err := s.repo.FindOpen(ctx, q, userID, courseID, time.Now().Add(-openOrderTTL))
		if err != nil {
			return err
		}
		// Открытая оплата по прежней цене переиспользуется; цену курса могли
		// поменять — тогда нужна новая оплата на новую сумму.
		if open != nil && open.CheckoutURL() != "" && open.AmountRub() == course.PriceRub {
			order = open
			return nil
		}
		o, err := ordersdomain.NewOrder(userID, courseID, course.PriceRub, s.gateway.Name())
		if err != nil {
			return err
		}
		if err := s.repo.Create(ctx, q, o); err != nil {
			return err
		}
		// Страница оплаты создаётся внутри транзакции: сбой провайдера откатывает
		// и заказ, а не оставляет заказ без оплаты.
		co, err := s.gateway.CreateCheckout(ctx, payments.CheckoutRequest{
			OrderID: o.ID(), AmountRub: o.AmountRub(), Description: course.Title,
			ReturnURL: fmt.Sprintf("%s/courses/%d?paid=1", s.webURL, courseID), CustomerEmail: email,
		})
		if err != nil {
			return fmt.Errorf("создание оплаты у провайдера: %w", err)
		}
		o.SetCheckout(co.URL, co.ProviderRef)
		if err := s.repo.SetCheckout(ctx, q, o.ID(), co.URL, co.ProviderRef); err != nil {
			return err
		}
		order = o
		return nil
	})
	if err != nil {
		return nil, err
	}
	return order, nil
}

// HandleEvent применяет проверенное уведомление провайдера. Идемпотентен: повтор
// webhook (провайдеры шлют их при любом не-2xx) ничего не дублирует. Оплата
// закрывает заказ ровно один раз (CAS pending→paid) и записывает покупателя на курс;
// запись выполняется и при повторе уже оплаченного заказа — если она упала в
// прошлый раз, повтор webhook её доделает.
func (s *Service) HandleEvent(ctx context.Context, ev payments.Event) error {
	order, err := s.repo.FindByID(ctx, ev.OrderID)
	if err != nil {
		return err
	}
	if order == nil {
		// Чужой или удалённый заказ: webhook подтверждаем, чтобы провайдер не
		// слал его бесконечно, но заметим в логе.
		slog.Warn("webhook по неизвестному заказу", "order_id", ev.OrderID, "ref", ev.ProviderRef)
		return nil
	}

	switch ev.Status {
	case payments.StatusPaid:
		// Сумма в уведомлении (если провайдер её прислал) должна совпасть с суммой
		// заказа: иначе курс не выдаём — такой платёж разбирает человек.
		if ev.AmountRub > 0 && ev.AmountRub != order.AmountRub() {
			slog.Error("сумма оплаты не совпала с заказом, доступ не выдан", "order_id", order.ID(), "ожидали", order.AmountRub(), "пришло", ev.AmountRub)
			_, err := s.repo.Transition(ctx, nil, order.ID(), ordersdomain.StatusPending, ordersdomain.StatusFailed, ev.ProviderRef)
			return err
		}
		if order.Status() != ordersdomain.StatusPaid {
			var changed bool
			if err := s.tx.WithinTx(ctx, func(q db.Querier) error {
				var err error
				if changed, err = s.repo.Transition(ctx, q, order.ID(), ordersdomain.StatusPending, ordersdomain.StatusPaid, ev.ProviderRef); err != nil || !changed {
					return err
				}
				return s.publisher.Publish(ctx, q, ordersdomain.OrderPaid{OrderID: order.ID(), UserID: order.UserID(), CourseID: order.CourseID(), AmountRub: order.AmountRub()})
			}); err != nil {
				return err
			}
			if !changed {
				// Параллельный webhook успел закрыть заказ раньше; если он закрыл его
				// не оплатой (отказ), записывать не за что.
				fresh, err := s.repo.FindByID(ctx, order.ID())
				if err != nil {
					return err
				}
				if fresh == nil || fresh.Status() != ordersdomain.StatusPaid {
					return nil
				}
			}
		}
		if order.UserID() == 0 {
			return nil // покупатель удалил аккаунт — записывать некого
		}
		return s.enroller.Enroll(ctx, order.UserID(), order.CourseID())

	case payments.StatusFailed, payments.StatusCanceled:
		to := ordersdomain.StatusFailed
		if ev.Status == payments.StatusCanceled {
			to = ordersdomain.StatusCanceled
		}
		_, err := s.repo.Transition(ctx, nil, order.ID(), ordersdomain.StatusPending, to, ev.ProviderRef)
		return err
	}
	return nil
}

// SimulatePaid — тестовая оплата своего заказа для dev-провайдера: делает то же,
// что пришедший от провайдера webhook «оплачено», но без подписи и HTTP. Доступна
// только при PAYMENT_PROVIDER=dev и только владельцу заказа.
func (s *Service) SimulatePaid(ctx context.Context, userID, orderID int64) (*ordersdomain.Order, error) {
	sim, ok := s.gateway.(payments.Simulator)
	if !ok {
		return nil, apperr.NotFound("тестовая оплата не включена")
	}
	order, err := s.repo.FindByID(ctx, orderID)
	if err != nil {
		return nil, err
	}
	if order == nil || order.UserID() != userID {
		return nil, apperr.NotFound("заказ не найден")
	}
	if err := s.HandleEvent(ctx, sim.SimulateEvent(order.ID(), payments.StatusPaid, order.AmountRub())); err != nil {
		return nil, err
	}
	return s.repo.FindByID(ctx, orderID)
}

// ConfirmManually — администратор подтверждает оплату, пришедшую мимо платформы
// (перевод на счёт, потерянный webhook): заказ становится оплаченным, покупатель
// записывается на курс. Работает из любого неоплаченного состояния (в том числе
// failed/canceled — провайдер мог прислать отказ, а деньги дойти). Идемпотентно: по
// уже оплаченному заказу только доделывает запись на курс. Действие админа пишется в
// лог — это денежная операция.
func (s *Service) ConfirmManually(ctx context.Context, adminID, orderID int64) (*ordersdomain.Order, error) {
	order, err := s.repo.FindByID(ctx, orderID)
	if err != nil {
		return nil, err
	}
	if order == nil {
		return nil, apperr.NotFound("заказ не найден")
	}
	if order.Status() != ordersdomain.StatusPaid {
		var changed bool
		if err := s.tx.WithinTx(ctx, func(q db.Querier) error {
			for _, from := range []ordersdomain.Status{ordersdomain.StatusPending, ordersdomain.StatusFailed, ordersdomain.StatusCanceled} {
				ok, err := s.repo.Transition(ctx, q, order.ID(), from, ordersdomain.StatusPaid, "")
				if err != nil {
					return err
				}
				if ok {
					changed = true
					break
				}
			}
			if !changed {
				return nil
			}
			return s.publisher.Publish(ctx, q, ordersdomain.OrderPaid{OrderID: order.ID(), UserID: order.UserID(), CourseID: order.CourseID(), AmountRub: order.AmountRub()})
		}); err != nil {
			return nil, err
		}
		if changed {
			slog.Warn("заказ подтверждён администратором вручную", "order_id", order.ID(), "admin_id", adminID, "было", string(order.Status()), "сумма", order.AmountRub())
		}
	}
	if order.UserID() != 0 {
		if err := s.enroller.Enroll(ctx, order.UserID(), order.CourseID()); err != nil {
			return nil, err
		}
	}
	return s.repo.FindByID(ctx, orderID)
}

// Cancel — администратор отменяет открытый заказ (покупатель передумал, оплата не
// придёт). Оплаченный не отменяется — возвраты делаются у провайдера, а доступ
// закрывает администратор отдельно. Повторная отмена — не ошибка.
func (s *Service) Cancel(ctx context.Context, adminID, orderID int64) (*ordersdomain.Order, error) {
	order, err := s.repo.FindByID(ctx, orderID)
	if err != nil {
		return nil, err
	}
	if order == nil {
		return nil, apperr.NotFound("заказ не найден")
	}
	switch order.Status() {
	case ordersdomain.StatusCanceled:
		return order, nil
	case ordersdomain.StatusPaid:
		return nil, apperr.Conflict("оплаченный заказ не отменяется")
	}
	if _, err := s.repo.Transition(ctx, nil, order.ID(), order.Status(), ordersdomain.StatusCanceled, ""); err != nil {
		return nil, err
	}
	slog.Info("заказ отменён администратором", "order_id", order.ID(), "admin_id", adminID)
	fresh, err := s.repo.FindByID(ctx, orderID)
	if err != nil {
		return nil, err
	}
	if fresh != nil && fresh.Status() == ordersdomain.StatusPaid {
		return nil, apperr.Conflict("заказ уже оплачен")
	}
	return fresh, nil
}
