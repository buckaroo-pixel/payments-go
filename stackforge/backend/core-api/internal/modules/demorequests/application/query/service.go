// Package query — список заявок для админа.
package query

import (
	"context"

	demorequestsport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/demorequests/application/port"
	demorequestsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/demorequests/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
)

type Service struct {
	repo demorequestsport.Repository
}

func NewService(repo demorequestsport.Repository) *Service {
	return &Service{repo: repo}
}

// List — страница заявок, свежие сверху, и их общее число по фильтру;
// state — пусто (все) или один из статусов.
func (s *Service) List(ctx context.Context, state string, limit int, cursor int64) ([]*demorequestsdomain.DemoRequest, int, error) {
	switch state {
	case "", demorequestsdomain.StateNew, demorequestsdomain.StateInProgress, demorequestsdomain.StateClosed:
	default:
		return nil, 0, apperr.Invalid("неизвестный статус: " + state)
	}
	return s.repo.List(ctx, state, limit, cursor)
}
