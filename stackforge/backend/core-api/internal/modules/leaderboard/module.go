// Package leaderboard — модуль лидербордов: Redis-проекция прогресса,
// заполняется событиями enrollment.ProgressUpdated.
package leaderboard

import (
	"context"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	goredis "github.com/redis/go-redis/v9"

	leaderboardconsumer "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/leaderboard/adapters/in/consumer"
	leaderboardhttp "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/leaderboard/adapters/in/http"
	leaderboardredis "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/leaderboard/adapters/out/redis"
	leaderboardcommand "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/leaderboard/application/command"
	leaderboardport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/leaderboard/application/port"
	leaderboardquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/leaderboard/application/query"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/broker"
)

// Module — собранный модуль leaderboard.
type Module struct {
	Command *leaderboardcommand.Service
	Query   *leaderboardquery.Service
}

// New строит модуль поверх Redis и query-сервисов соседей.
func New(redisClient *goredis.Client, courses leaderboardport.CourseReader, users leaderboardport.UserReader) *Module {
	repo := leaderboardredis.NewRepository(redisClient)
	return &Module{
		Command: leaderboardcommand.NewService(repo),
		Query:   leaderboardquery.NewService(repo, courses, users),
	}
}

// RegisterRoutes монтирует HTTP-маршруты модуля.
func (m *Module) RegisterRoutes(r chi.Router) {
	leaderboardhttp.RegisterRoutes(r, m.Query)
}

// RegisterConsumers подписывает модуль на доменные события.
func (m *Module) RegisterConsumers(ctx context.Context, br *broker.Broker, pool *pgxpool.Pool) error {
	return leaderboardconsumer.SubscribeAll(ctx, br, pool, m.Command)
}
