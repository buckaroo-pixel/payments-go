// Package enrollment — модуль записей на курсы и прогресса: собирает свой
// репозиторий, публикатор событий и command/query-сервисы.
package enrollment

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	enrollmenthttp "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/enrollment/adapters/in/http"
	enrollmentpostgres "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/enrollment/adapters/out/postgres"
	enrollmentpublisher "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/enrollment/adapters/out/publisher"
	enrollmentcommand "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/enrollment/application/command"
	enrollmentport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/enrollment/application/port"
	enrollmentquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/enrollment/application/query"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/event"
)

// Module — собранный модуль enrollment.
type Module struct {
	Command *enrollmentcommand.Service
	Query   *enrollmentquery.Service
}

// New строит модуль поверх Postgres, общего паблишера и query-сервисов соседей.
func New(pool *pgxpool.Pool, tx db.Transactor, publisher event.Publisher, courses enrollmentport.CourseReader, users enrollmentport.UserReader) *Module {
	repo := enrollmentpostgres.NewRepository(pool)
	return &Module{
		Command: enrollmentcommand.NewService(repo, tx, enrollmentpublisher.New(publisher), courses),
		Query:   enrollmentquery.NewService(repo, courses, users),
	}
}

// RegisterRoutes монтирует HTTP-маршруты модуля.
func (m *Module) RegisterRoutes(r chi.Router, canGradeAndView func(http.Handler) http.Handler) {
	enrollmenthttp.RegisterRoutes(r, m.Query, canGradeAndView)
}
