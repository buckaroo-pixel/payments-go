// Package activity — модуль ленты активности: собирает свой репозиторий,
// command/query-сервисы, регистрирует HTTP-маршруты (только чтение) и
// подписку на submissions.Graded/duels.Finished.
package activity

import (
	"context"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	activityconsumer "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/activity/adapters/in/consumer"
	activityhttp "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/activity/adapters/in/http"
	activitypostgres "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/activity/adapters/out/postgres"
	activitycommand "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/activity/application/command"
	activityport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/activity/application/port"
	activityquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/activity/application/query"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/broker"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
)

// Module — собранный модуль activity.
type Module struct {
	Command *activitycommand.Service
	Query   *activityquery.Service
}

// New строит модуль поверх Postgres, tasks/lessons/submissions/rank/duels —
// узких read-портов на соседей (см. application/port).
func New(
	pool *pgxpool.Pool, tx db.Transactor,
	tasks activityport.TaskReader, lessons activityport.LessonReader,
	submissions activityport.SubmissionsReader, rank activityport.RankReader, duelRating activityport.DuelRatingReader,
) *Module {
	repo := activitypostgres.NewRepository(pool)
	return &Module{
		Command: activitycommand.NewService(repo, tx, tasks, lessons, submissions, rank, duelRating),
		Query:   activityquery.NewService(repo),
	}
}

// RegisterRoutes монтирует HTTP-маршруты модуля (только чтение).
func (m *Module) RegisterRoutes(r chi.Router) {
	activityhttp.RegisterRoutes(r, m.Query)
}

// RegisterConsumers подписывает модуль на доменные события.
func (m *Module) RegisterConsumers(ctx context.Context, br *broker.Broker, pool *pgxpool.Pool) error {
	return activityconsumer.SubscribeAll(ctx, br, pool, m.Command)
}
