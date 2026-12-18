// Package seasons — сезоны додзё, титул сезона и недельное движение по
// обеим лестницам — очкам додзё и Эло дуэлей (Волна 2, Блок 10).
package seasons

import (
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	seasonshttp "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/seasons/adapters/in/http"
	seasonspostgres "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/seasons/adapters/out/postgres"
	seasonscommand "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/seasons/application/command"
	seasonsport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/seasons/application/port"
	seasonsquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/seasons/application/query"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
)

type Module struct {
	Command *seasonscommand.Service
	Query   *seasonsquery.Service
}

func New(pool *pgxpool.Pool, tx db.Transactor, ladder seasonsport.LadderReader, elo seasonsport.EloLadderReader, users seasonsport.UserReader) *Module {
	repo := seasonspostgres.NewRepository(pool)
	return &Module{Command: seasonscommand.NewService(repo, tx, ladder, elo), Query: seasonsquery.NewService(repo, ladder, elo, users)}
}

func (m *Module) RegisterRoutes(r chi.Router) { seasonshttp.RegisterRoutes(r, m.Command, m.Query) }
