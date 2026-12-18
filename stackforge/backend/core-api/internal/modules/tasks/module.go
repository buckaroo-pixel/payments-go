// Package tasks — модуль задач и тест-кейсов: собирает свой репозиторий,
// публикатор событий и command/query-сервисы, регистрирует HTTP-маршруты.
package tasks

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	taskshttp "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/tasks/adapters/in/http"
	taskspostgres "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/tasks/adapters/out/postgres"
	taskspublisher "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/tasks/adapters/out/publisher"
	taskscommand "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/tasks/application/command"
	tasksport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/tasks/application/port"
	tasksquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/tasks/application/query"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/event"
)

// Module — собранный модуль tasks.
type Module struct {
	Command *taskscommand.Service
	Query   *tasksquery.Service
}

// NewRepository — вынесен из New(...): submissions/sandboxsessions/groups/
// duels/notifications нужен tasks.Query ещё до того, как весь модуль tasks
// готов к сборке (полному tasks.New нужен controlRuns — узкий порт на
// submissions.Query, а submissions сам зависит от tasks; прямой мост создал
// бы цикл, см. composition.go — тот же приём, что и у duels.NewRepository).
func NewRepository(pool *pgxpool.Pool) tasksport.Repository {
	return taskspostgres.NewRepository(pool)
}

// NewQuery — ранний query-сервис для composition.go (см. NewRepository).
func NewQuery(repo tasksport.Repository, courses tasksport.CourseReader) *tasksquery.Service {
	return tasksquery.NewService(repo, courses)
}

// New строит модуль поверх уже готового репозитория (см. NewRepository),
// общего паблишера, courses, lessons и controlRuns (мост на submissions.Query,
// см. Волна 2, Блок 4, tasksport.ControlRunReader).
func New(repo tasksport.Repository, tx db.Transactor, publisher event.Publisher, courses tasksport.CourseReader, lessons tasksport.LessonReader, controlRuns tasksport.ControlRunReader) *Module {
	return &Module{
		Command: taskscommand.NewService(repo, tx, taskspublisher.New(publisher), courses, lessons, controlRuns),
		Query:   tasksquery.NewService(repo, courses),
	}
}

// RegisterRoutes монтирует HTTP-маршруты модуля.
func (m *Module) RegisterRoutes(r chi.Router, canManage func(http.Handler) http.Handler) {
	taskshttp.RegisterRoutes(r, m.Command, m.Query, canManage)
}
