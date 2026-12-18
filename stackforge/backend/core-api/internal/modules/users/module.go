// Package users — модуль пользователей: собирает свой репозиторий,
// публикатор событий и command/query-сервисы, регистрирует HTTP-маршруты.
package users

import (
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	usershttp "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/users/adapters/in/http"
	userspostgres "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/users/adapters/out/postgres"
	userspublisher "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/users/adapters/out/publisher"
	userscommand "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/users/application/command"
	usersquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/users/application/query"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/event"
)

// Module — собранный модуль users.
type Module struct {
	Command *userscommand.Service
	Query   *usersquery.Service
}

// New строит модуль поверх Postgres и общего паблишера платформы.
func New(pool *pgxpool.Pool, tx db.Transactor, publisher event.Publisher) *Module {
	repo := userspostgres.NewRepository(pool)
	return &Module{
		Command: userscommand.NewService(repo, tx, userspublisher.New(publisher)),
		Query:   usersquery.NewService(repo),
	}
}

// RegisterRoutes монтирует HTTP-маршруты модуля.
func (m *Module) RegisterRoutes(r chi.Router) {
	usershttp.RegisterRoutes(r, m.Command)
	usershttp.RegisterPublicSearchRoutes(r, m.Query)
	usershttp.RegisterAdminRoleRoutes(r, m.Command)
}
