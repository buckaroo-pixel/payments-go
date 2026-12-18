// Package sandboxsessions — модуль сессий SSH-песочниц: собирает свой
// репозиторий и command/query-сервисы, регистрирует HTTP-маршруты.
package sandboxsessions

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	sandboxsessionshttp "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/sandboxsessions/adapters/in/http"
	sandboxsessionspostgres "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/sandboxsessions/adapters/out/postgres"
	sandboxsessionscommand "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/sandboxsessions/application/command"
	sandboxsessionsport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/sandboxsessions/application/port"
	sandboxsessionsquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/sandboxsessions/application/query"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/orchestratorclient"
)

// Module — собранный модуль sandboxsessions.
type Module struct {
	Command *sandboxsessionscommand.Service
	Query   *sandboxsessionsquery.Service
}

// New строит модуль поверх Postgres, tasks и клиента orchestrator.
func New(pool *pgxpool.Pool, tasks sandboxsessionsport.TaskReader, orchestrator *orchestratorclient.Client, defaultTTL time.Duration) *Module {
	repo := sandboxsessionspostgres.NewRepository(pool)
	return &Module{
		Command: sandboxsessionscommand.NewService(repo, tasks, orchestrator, defaultTTL),
		Query:   sandboxsessionsquery.NewService(repo),
	}
}

// RegisterRoutes монтирует HTTP-маршруты модуля.
func (m *Module) RegisterRoutes(r chi.Router, rateLimitStart func(http.Handler) http.Handler) {
	sandboxsessionshttp.RegisterRoutes(r, m.Command, rateLimitStart)
}
