// Package judge — модуль проверки кода задач code_judge: собирает движок
// проверки (go-judge) и command-сервис, регистрирует HTTP-маршруты.
package judge

import (
	"github.com/go-chi/chi/v5"

	judgehttp "gitlab.devais.tech/ais/stackforge/services/orchestrator/internal/modules/judge/adapters/in/http"
	judgegojudge "gitlab.devais.tech/ais/stackforge/services/orchestrator/internal/modules/judge/adapters/out/gojudge"
	judgecommand "gitlab.devais.tech/ais/stackforge/services/orchestrator/internal/modules/judge/application/command"
)

// Module — собранный модуль judge.
type Module struct {
	Command *judgecommand.Service
}

// New строит модуль поверх go-judge по адресу goJudgeURL.
func New(goJudgeURL string) *Module {
	return &Module{Command: judgecommand.NewService(judgegojudge.New(goJudgeURL))}
}

// RegisterRoutes монтирует HTTP-маршруты модуля.
func (m *Module) RegisterRoutes(r chi.Router) {
	judgehttp.RegisterRoutes(r, m.Command)
}
