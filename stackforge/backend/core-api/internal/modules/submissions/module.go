// Package submissions — модуль сабмитов (автопроверка кода и чекеры
// песочниц): собирает свой репозиторий, публикатор событий и
// command/query-сервисы, регистрирует HTTP-маршруты.
package submissions

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	submissionshttp "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/submissions/adapters/in/http"
	submissionspostgres "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/submissions/adapters/out/postgres"
	submissionspublisher "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/submissions/adapters/out/publisher"
	submissionscommand "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/submissions/application/command"
	submissionsport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/submissions/application/port"
	submissionsquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/submissions/application/query"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/orchestratorclient"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/event"
)

// Module — собранный модуль submissions.
type Module struct {
	Command *submissionscommand.Service
	Query   *submissionsquery.Service
}

// New строит модуль поверх Postgres, общего паблишера и соседних сервисов.
// activeDuels — есть ли у участника активная дуэль по задаче прямо сейчас
// (Волна 2, Блок 1: duel_id на сабмите); duelsquery.Service подставляется
// сюда напрямую из composition.go — структурно совпадает с
// submissionsport.ActiveDuelFinder, отдельного моста не нужно (тот же
// приём, что и у profile для DuelRatingReader).
func New(
	pool *pgxpool.Pool, tx db.Transactor, publisher event.Publisher,
	tasks submissionsport.TaskReader, enrollment submissionsport.EnrollmentProgressRecomputer,
	sandbox submissionsport.SandboxSessionReader, sandboxEnder submissionsport.SandboxSessionEnder,
	orchestrator *orchestratorclient.Client, activeDuels submissionsport.ActiveDuelFinder,
) *Module {
	repo := submissionspostgres.NewRepository(pool)
	return &Module{
		Command: submissionscommand.NewService(repo, tx, submissionspublisher.New(publisher), tasks, enrollment, sandbox, sandboxEnder, orchestrator, activeDuels),
		Query:   submissionsquery.NewService(repo, tasks),
	}
}

// RegisterRoutes монтирует HTTP-маршруты модуля.
func (m *Module) RegisterRoutes(r chi.Router, rateLimitSubmitCode, rateLimitTriggerCheck, canGradeAndView, canManage func(http.Handler) http.Handler) {
	submissionshttp.RegisterRoutes(r, m.Command, m.Query, rateLimitSubmitCode, rateLimitTriggerCheck, canGradeAndView, canManage)
}
