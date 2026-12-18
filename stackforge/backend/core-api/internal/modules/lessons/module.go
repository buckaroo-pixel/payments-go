// Package lessons — модуль уроков: собирает свой репозиторий, публикатор
// событий и command/query-сервисы, регистрирует HTTP-маршруты.
package lessons

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	lessonshttp "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/lessons/adapters/in/http"
	lessonspostgres "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/lessons/adapters/out/postgres"
	lessonspublisher "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/lessons/adapters/out/publisher"
	lessonscommand "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/lessons/application/command"
	lessonsport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/lessons/application/port"
	lessonsquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/lessons/application/query"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/event"
)

// Module — собранный модуль lessons.
type Module struct {
	Command *lessonscommand.Service
	Query   *lessonsquery.Service
}

// New строит модуль поверх Postgres, общего паблишера и courses.
func New(pool *pgxpool.Pool, tx db.Transactor, publisher event.Publisher, courses lessonsport.CourseReader) *Module {
	repo := lessonspostgres.NewRepository(pool)
	return &Module{
		Command: lessonscommand.NewService(repo, tx, lessonspublisher.New(publisher), courses),
		Query:   lessonsquery.NewService(repo, courses),
	}
}

// RegisterRoutes монтирует HTTP-маршруты модуля.
func (m *Module) RegisterRoutes(r chi.Router, canManage func(http.Handler) http.Handler) {
	lessonshttp.RegisterRoutes(r, m.Command, m.Query, canManage)
}
