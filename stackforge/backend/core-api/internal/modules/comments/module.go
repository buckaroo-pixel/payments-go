// Package comments — модуль обсуждений задач: Postgres для комментариев и
// веток ответов, Redis для живых реакций («нравится»/«не нравится»); собирает command/query-сервисы и
// регистрирует HTTP-маршруты.
package comments

import (
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	goredis "github.com/redis/go-redis/v9"

	commentshttp "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/comments/adapters/in/http"
	commentspostgres "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/comments/adapters/out/postgres"
	commentsredis "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/comments/adapters/out/redis"
	commentscommand "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/comments/application/command"
	commentsport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/comments/application/port"
	commentsquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/comments/application/query"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
)

// Module — собранный модуль comments.
type Module struct {
	Command *commentscommand.Service
	Query   *commentsquery.Service

	httpUsers       commentshttp.UserReader
	httpSubmissions commentshttp.SubmissionReader
}

// New строит модуль поверх Postgres, Redis, tasks и submissions.
func New(pool *pgxpool.Pool, redisClient *goredis.Client, tx db.Transactor, tasks commentsport.TaskReader, submissions commentsport.SubmissionReader, httpUsers commentshttp.UserReader, httpSubmissions commentshttp.SubmissionReader) *Module {
	repo := commentspostgres.NewRepository(pool)
	reactions := commentsredis.NewRepository(redisClient)
	return &Module{
		Command:   commentscommand.NewService(repo, reactions, tx, tasks, submissions),
		Query:     commentsquery.NewService(repo, reactions, tasks, submissions, commentsredis.NewSnapshots(redisClient)),
		httpUsers: httpUsers, httpSubmissions: httpSubmissions,
	}
}

// RegisterRoutes монтирует HTTP-маршруты модуля; users и submissions нужны
// только HTTP-слою для обогащения ответа (имя и ник автора, код решения).
func (m *Module) RegisterRoutes(r chi.Router) {
	commentshttp.RegisterRoutes(r, m.Command, m.Query, m.httpUsers, m.httpSubmissions)
}
