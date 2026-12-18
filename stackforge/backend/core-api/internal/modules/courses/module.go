// Package courses — модуль курсов: собирает свой репозиторий, публикатор
// событий и command/query-сервисы, регистрирует HTTP-маршруты.
package courses

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	courseshttp "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/courses/adapters/in/http"
	coursespostgres "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/courses/adapters/out/postgres"
	coursespublisher "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/courses/adapters/out/publisher"
	coursescommand "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/courses/application/command"
	coursesquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/courses/application/query"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/event"
)

// Module — собранный модуль courses.
type Module struct {
	Command *coursescommand.Service
	Query   *coursesquery.Service
}

// New строит модуль поверх Postgres и общего паблишера платформы.
func New(pool *pgxpool.Pool, tx db.Transactor, publisher event.Publisher) *Module {
	repo := coursespostgres.NewRepository(pool)
	return &Module{
		Command: coursescommand.NewService(repo, tx, coursespublisher.New(publisher)),
		Query:   coursesquery.NewService(repo),
	}
}

// RegisterRoutes монтирует HTTP-маршруты модуля.
func (m *Module) RegisterRoutes(r chi.Router, canManage func(http.Handler) http.Handler) {
	courseshttp.RegisterRoutes(r, m.Command, m.Query, canManage)
}
