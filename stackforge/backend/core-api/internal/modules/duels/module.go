// Package duels — модуль дуэлей один-на-один: собирает свой репозиторий,
// публикатор событий и command/query-сервисы, регистрирует HTTP-маршруты и
// подписку на submissions.Graded.
package duels

import (
	"context"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	duelsconsumer "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/duels/adapters/in/consumer"
	duelshttp "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/duels/adapters/in/http"
	duelspostgres "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/duels/adapters/out/postgres"
	duelspublisher "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/duels/adapters/out/publisher"
	duelscommand "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/duels/application/command"
	duelsport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/duels/application/port"
	duelsquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/duels/application/query"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/broker"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/event"
)

// Module — собранный модуль duels.
type Module struct {
	Command *duelscommand.Service
	Query   *duelsquery.Service

	httpUsers    duelshttp.UserReader
	httpTasks    duelshttp.TaskTitleReader
	httpDan      duelshttp.DanReader
	httpProgress duelshttp.ProgressReader
}

// NewRepository — вынесен из New(...): submissions нужна активная дуэль
// участника ещё до того, как весь модуль duels готов к сборке (duels
// зависит от rank, rank — от submissions; см. composition.go, "ранний"
// duelsquery.Service). Тот же repo передаётся и сюда, и в New(...) ниже —
// два лёгких duelsquery.Service поверх одного репозитория, не два разных
// источника истины.
func NewRepository(pool *pgxpool.Pool) duelsport.Repository {
	return duelspostgres.NewRepository(pool)
}

// NewQuery — тот самый ранний query-сервис для composition.go (см.
// NewRepository). Стоит отдельно от New(...), потому что New(...) уже
// собирает command/HTTP-обвязку, которой рано ещё не существует. progress
// здесь nil: этот экземпляр используется только ради FindActiveDuelID
// (мост ActiveDuelFinder для submissions), до разрешения истёкшей гонки на
// чтении он не доходит — publisher передаём настоящий (доступен уже на
// старте composition.Build), на случай если это когда-нибудь перестанет
// быть так.
func NewQuery(repo duelsport.Repository, tx db.Transactor, publisher event.Publisher) *duelsquery.Service {
	return duelsquery.NewService(repo, tx, nil, duelspublisher.New(publisher))
}

// New строит модуль поверх уже готового репозитория (см. NewRepository),
// общего паблишера, tasks и users. httpTasks — названия задач для списка
// «мои дуэли» (мост на tasks). httpDan — дан по рейтингу для комнаты
// дуэли (см. duelshttp.roomView), мост на rank (internal/platform/
// composition/bridge). progress — счёт тестов участников для разрешения
// истёкшей гонки (см. duelsport.ProgressReader) — мост на submissions.Query.
func New(repo duelsport.Repository, tx db.Transactor, publisher event.Publisher, tasks duelsport.TaskReader, users duelsport.UserReader, httpUsers duelshttp.UserReader, httpTasks duelshttp.TaskTitleReader, httpDan duelshttp.DanReader, progress duelsport.ProgressReader) *Module {
	return &Module{
		Command:      duelscommand.NewService(repo, tx, duelspublisher.New(publisher), tasks, users),
		Query:        duelsquery.NewService(repo, tx, progress, duelspublisher.New(publisher)),
		httpUsers:    httpUsers,
		httpTasks:    httpTasks,
		httpDan:      httpDan,
		httpProgress: progress,
	}
}

// RegisterRoutes монтирует HTTP-маршруты модуля. m.Query подставляется и как
// duelshttp.RatingReader/RatingSnapshotReader — структурно совпадает (методы
// Rating/RatingSnapshot), отдельного моста не нужно (тот же приём, что и в
// profile для DuelRatingReader). m.httpProgress — тот же progress, что пришёл
// в New(...) (submissions.Query).
func (m *Module) RegisterRoutes(r chi.Router) {
	duelshttp.RegisterRoutes(r, m.Command, m.Query, m.httpUsers, m.httpTasks, m.Query, m.httpDan, m.Query, m.httpProgress)
}

// RegisterConsumers подписывает модуль на доменные события.
func (m *Module) RegisterConsumers(ctx context.Context, br *broker.Broker, pool *pgxpool.Pool) error {
	return duelsconsumer.SubscribeAll(ctx, br, pool, m.Command)
}
