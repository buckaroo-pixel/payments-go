package bridge

import (
	"context"

	coursesdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/courses/domain"
	enrollmentcommand "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/enrollment/application/command"
	enrollmentquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/enrollment/application/query"
	ordersport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/orders/application/port"
	usersquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/users/application/query"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
)

// OrdersCourse переводит курс в локальный тип orders: можно ли купить и за сколько.
func OrdersCourse(c *coursesdomain.Course) ordersport.Course {
	return ordersport.Course{Title: c.Title(), Platform: c.Platform(), Live: c.State() == coursesdomain.StateLive, PriceRub: c.PriceRub()}
}

// OrdersEnroller — мост enrollment к ordersport.Enroller (запись покупателя).
type OrdersEnroller struct {
	cmd *enrollmentcommand.Service
	qry *enrollmentquery.Service
}

func NewOrdersEnroller(cmd *enrollmentcommand.Service, qry *enrollmentquery.Service) *OrdersEnroller {
	return &OrdersEnroller{cmd: cmd, qry: qry}
}

func (e *OrdersEnroller) Enroll(ctx context.Context, userID, courseID int64) error {
	_, err := e.cmd.Enroll(ctx, userID, courseID)
	return err
}

func (e *OrdersEnroller) Enrolled(ctx context.Context, userID, courseID int64) (bool, error) {
	return e.qry.Enrolled(ctx, userID, courseID)
}

// OrdersUsers — мост users к ordersport.UserReader (почта покупателя для чека).
type OrdersUsers struct {
	q *usersquery.Service
}

func NewOrdersUsers(q *usersquery.Service) *OrdersUsers { return &OrdersUsers{q: q} }

func (u *OrdersUsers) Email(ctx context.Context, userID int64) (string, error) {
	user, err := u.q.GetByID(ctx, userID)
	if err != nil {
		return "", err
	}
	if user == nil {
		return "", apperr.NotFound("пользователь не найден")
	}
	return user.Email(), nil
}
