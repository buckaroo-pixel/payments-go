// Package command — операции sandbox, которые мутируют состояние песочницы
// (создание, выполнение команды, терминал, уничтожение, сбор просроченных).
package command

import (
	"context"
	"time"

	sandboxport "gitlab.devais.tech/ais/stackforge/services/orchestrator/internal/modules/sandbox/application/port"
	sandboxdomain "gitlab.devais.tech/ais/stackforge/services/orchestrator/internal/modules/sandbox/domain"
)

type Service struct {
	sb sandboxport.Sandbox
}

func NewService(sb sandboxport.Sandbox) *Service {
	return &Service{sb: sb}
}

func (s *Service) Create(ctx context.Context, taskID string, ttl time.Duration) (*sandboxdomain.Info, error) {
	return s.sb.Create(ctx, taskID, ttl)
}

func (s *Service) Exec(ctx context.Context, id string, cmd []string, stdin string) (*sandboxdomain.ExecResult, error) {
	return s.sb.Exec(ctx, id, cmd, stdin)
}

func (s *Service) AttachTerminal(ctx context.Context, id string, cols, rows uint16) (sandboxport.TerminalSession, error) {
	return s.sb.AttachTerminal(ctx, id, cols, rows)
}

func (s *Service) Destroy(ctx context.Context, id string) error {
	return s.sb.Destroy(ctx, id)
}

// Reap уничтожает песочницы с истёкшим TTL — единственная защита от утечки
// контейнеров, если студент просто закрыл вкладку, не завершив сессию явно.
func (s *Service) Reap(ctx context.Context) (int, error) {
	return s.sb.Reap(ctx)
}
