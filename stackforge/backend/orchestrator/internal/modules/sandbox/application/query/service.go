// Package query — операции sandbox, которые только читают.
package query

import (
	"context"

	sandboxport "gitlab.devais.tech/ais/stackforge/services/orchestrator/internal/modules/sandbox/application/port"
	sandboxdomain "gitlab.devais.tech/ais/stackforge/services/orchestrator/internal/modules/sandbox/domain"
)

type Service struct {
	sb sandboxport.Sandbox
}

func NewService(sb sandboxport.Sandbox) *Service {
	return &Service{sb: sb}
}

func (s *Service) Status(ctx context.Context, id string) (*sandboxdomain.Info, error) {
	return s.sb.Status(ctx, id)
}
