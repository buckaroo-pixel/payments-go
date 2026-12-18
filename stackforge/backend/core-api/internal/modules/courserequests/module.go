// Package courserequests — заявки вуза на правку курса (Волна 2, Блок 8).
package courserequests

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	crhttp "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/courserequests/adapters/in/http"
	crpostgres "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/courserequests/adapters/out/postgres"
	crcommand "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/courserequests/application/command"
	crport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/courserequests/application/port"
	crquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/courserequests/application/query"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
)

type Module struct {
	Command *crcommand.Service
	Query   *crquery.Service
}

func New(pool *pgxpool.Pool, tx db.Transactor, groups crport.GroupReader, courses crport.CourseReader, users crport.UserReader) *Module {
	repo := crpostgres.NewRepository(pool)
	return &Module{Command: crcommand.NewService(repo, tx, groups), Query: crquery.NewService(repo, groups, courses, users)}
}

func (m *Module) RegisterRoutes(r chi.Router, canManage, canView func(http.Handler) http.Handler) {
	crhttp.RegisterRoutes(r, m.Command, m.Query, canManage, canView)
}
