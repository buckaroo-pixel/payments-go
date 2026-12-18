// Package command — единственная операция judge (отправка кода на проверку) —
// формально не мутирует состояние orchestrator, но делегирует внешний вызов
// с побочным эффектом (сама проверка в движке), поэтому это command, а не
// query — тот же принцип, что и у submissions.command, вызывающего
// проверку/песочницу на стороне core-api.
package command

import (
	"context"

	judgeport "gitlab.devais.tech/ais/stackforge/services/orchestrator/internal/modules/judge/application/port"
	judgedomain "gitlab.devais.tech/ais/stackforge/services/orchestrator/internal/modules/judge/domain"
)

type Service struct {
	engine judgeport.Judge
}

func NewService(engine judgeport.Judge) *Service {
	return &Service{engine: engine}
}

func (s *Service) Submit(ctx context.Context, req judgedomain.SubmitRequest) (*judgedomain.Result, error) {
	return s.engine.Submit(ctx, req)
}
