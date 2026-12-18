// Package query — операции orders, которые только читают.
package query

import (
	"context"

	ordersport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/orders/application/port"
	ordersdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/orders/domain"
)

type Service struct {
	repo ordersport.Repository
}

func NewService(repo ordersport.Repository) *Service { return &Service{repo: repo} }

// Latest — последний заказ пользователя по курсу; nil — покупки не было.
func (s *Service) Latest(ctx context.Context, userID, courseID int64) (*ordersdomain.Order, error) {
	return s.repo.LatestByUserCourse(ctx, userID, courseID)
}

// List — страница заказов под фильтром (новые сверху) и их число.
func (s *Service) List(ctx context.Context, f ordersdomain.Filter, cursor int64, limit int) ([]*ordersdomain.Order, int, error) {
	return s.repo.List(ctx, f, cursor, limit)
}

// Summary — заказы и выручка по статусам.
func (s *Service) Summary(ctx context.Context) (ordersdomain.Summary, error) {
	return s.repo.Summary(ctx)
}
