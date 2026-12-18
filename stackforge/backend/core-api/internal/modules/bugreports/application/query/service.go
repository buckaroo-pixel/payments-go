// Package query — список баг-репортов для админа.
package query

import (
	"context"

	bugreportsport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/bugreports/application/port"
	bugreportsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/bugreports/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
)

type Service struct {
	repo bugreportsport.Repository
}

func NewService(repo bugreportsport.Repository) *Service {
	return &Service{repo: repo}
}

func (s *Service) List(ctx context.Context, state string, limit int, cursor int64) ([]bugreportsdomain.Item, int, error) {
	switch state {
	case "", bugreportsdomain.StateNew, bugreportsdomain.StateClosed:
	default:
		return nil, 0, apperr.Invalid("неизвестный статус: " + state)
	}
	return s.repo.List(ctx, state, limit, cursor)
}
