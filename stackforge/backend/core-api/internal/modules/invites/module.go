// Package invites — модуль приглашений на курс: собирает свой репозиторий,
// публикатор событий и command/query-сервисы, регистрирует HTTP-маршруты и
// подписки на события (автопогашение и письма).
package invites

import (
	"context"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	invitesconsumer "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/invites/adapters/in/consumer"
	inviteshttp "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/invites/adapters/in/http"
	invitespostgres "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/invites/adapters/out/postgres"
	invitespublisher "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/invites/adapters/out/publisher"
	invitescommand "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/invites/application/command"
	invitesport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/invites/application/port"
	invitesquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/invites/application/query"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/broker"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/event"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/mailer"
)

// Module — собранный модуль invites.
type Module struct {
	Command *invitescommand.Service
	Query   *invitesquery.Service

	courses invitesport.CourseReader
}

// New строит модуль поверх Postgres, общего паблишера, courses, enrollment и users.
func New(pool *pgxpool.Pool, tx db.Transactor, publisher event.Publisher, courses invitesport.CourseReader, enrollment invitesport.EnrollmentEnroller, users invitesport.UserReader) *Module {
	repo := invitespostgres.NewRepository(pool)
	return &Module{
		Command: invitescommand.NewService(repo, tx, invitespublisher.New(publisher), courses, enrollment, users),
		Query:   invitesquery.NewService(repo),
		courses: courses,
	}
}

// RegisterRoutes монтирует HTTP-маршруты модуля.
func (m *Module) RegisterRoutes(r chi.Router, canGradeAndView func(http.Handler) http.Handler) {
	inviteshttp.RegisterRoutes(r, m.Command, m.Query, canGradeAndView)
}

// RegisterConsumers подписывает модуль на доменные события.
func (m *Module) RegisterConsumers(ctx context.Context, br *broker.Broker, pool *pgxpool.Pool, mailerClient mailer.Mailer, webPublicURL string) error {
	return invitesconsumer.SubscribeAll(ctx, br, pool, m.Command, m.courses, mailerClient, webPublicURL)
}
