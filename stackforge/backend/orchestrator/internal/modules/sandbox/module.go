// Package sandbox — модуль SSH-песочниц (курс DevOps): собирает реализацию
// порта Sandbox поверх Docker и command/query-сервисы, регистрирует
// HTTP-маршруты.
package sandbox

import (
	"github.com/go-chi/chi/v5"
	"github.com/moby/moby/client"

	sandboxhttp "gitlab.devais.tech/ais/stackforge/services/orchestrator/internal/modules/sandbox/adapters/in/http"
	sandboxdocker "gitlab.devais.tech/ais/stackforge/services/orchestrator/internal/modules/sandbox/adapters/out/docker"
	sandboxcommand "gitlab.devais.tech/ais/stackforge/services/orchestrator/internal/modules/sandbox/application/command"
	sandboxquery "gitlab.devais.tech/ais/stackforge/services/orchestrator/internal/modules/sandbox/application/query"
)

// Module — собранный модуль sandbox.
type Module struct {
	Command *sandboxcommand.Service
	Query   *sandboxquery.Service
}

// New строит модуль поверх Docker-реализации порта Sandbox.
func New(cli *client.Client, network, image string, limits sandboxdocker.Limits) *Module {
	adapter := sandboxdocker.NewDockerSandbox(cli, network, image, limits)
	return &Module{
		Command: sandboxcommand.NewService(adapter),
		Query:   sandboxquery.NewService(adapter),
	}
}

// RegisterRoutes монтирует HTTP-маршруты модуля.
func (m *Module) RegisterRoutes(r chi.Router) {
	sandboxhttp.RegisterRoutes(r, m.Command, m.Query)
}
