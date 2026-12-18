// Package query — единственная читающая операция sandboxsessions:
// ActiveSandboxID.
package query

import (
	"context"

	sandboxsessionsport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/sandboxsessions/application/port"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
)

type Service struct {
	repo sandboxsessionsport.Repository
}

func NewService(repo sandboxsessionsport.Repository) *Service {
	return &Service{repo: repo}
}

// ActiveSandboxID — гарантированно песочница именно этого userID для именно
// этой задачи, а не произвольный чужой идентификатор. Два вызывающих:
// submissions.TriggerCheck (вместо доверия sandbox_id от клиента) и
// platform/httpserver.handleResolveSandbox (резолв terminal-proxy к сессии
// терминала).
func (s *Service) ActiveSandboxID(ctx context.Context, userID, taskID int64) (string, error) {
	existing, err := s.repo.FindByUserAndTask(ctx, userID, taskID)
	if err != nil {
		return "", err
	}
	if existing == nil {
		return "", apperr.NotFound("сначала запустите песочницу для этой задачи")
	}
	return existing.SandboxID(), nil
}
