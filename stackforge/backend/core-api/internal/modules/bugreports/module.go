// Package bugreports — баг-репорты пользователей (кнопка с жучком в шапке):
// отправка и список со статусом для админа. Листовой модуль, соседей не знает.
package bugreports

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	bugreportshttp "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/bugreports/adapters/in/http"
	bugreportspostgres "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/bugreports/adapters/out/postgres"
	bugreportscommand "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/bugreports/application/command"
	bugreportsquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/bugreports/application/query"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
)

type Module struct {
	Command *bugreportscommand.Service
	Query   *bugreportsquery.Service
}

func New(pool *pgxpool.Pool, tx db.Transactor) *Module {
	repo := bugreportspostgres.NewRepository(pool, tx)
	return &Module{Command: bugreportscommand.NewService(repo), Query: bugreportsquery.NewService(repo)}
}

func (m *Module) RegisterRoutes(r chi.Router, limit, canManage func(http.Handler) http.Handler) {
	bugreportshttp.RegisterRoutes(r, m.Command, m.Query, limit, canManage)
}
