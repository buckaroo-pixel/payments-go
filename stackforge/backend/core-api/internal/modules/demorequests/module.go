// Package demorequests — заявки вуза на демо с лендинга: публичная форма,
// список для админа, событие DemoRequested для отправки в CRM.
package demorequests

import (
	"context"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	demorequestsconsumer "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/demorequests/adapters/in/consumer"
	demorequestshttp "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/demorequests/adapters/in/http"
	demorequestscrm "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/demorequests/adapters/out/crm"
	demorequestspostgres "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/demorequests/adapters/out/postgres"
	demorequestspublisher "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/demorequests/adapters/out/publisher"
	demorequestscommand "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/demorequests/application/command"
	demorequestsport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/demorequests/application/port"
	demorequestsquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/demorequests/application/query"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/broker"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/event"
)

type Module struct {
	Command *demorequestscommand.Service
	Query   *demorequestsquery.Service
}

// CRMConfig — адрес WayCRM и ключ с правом leads:write; пустые — отправка
// в CRM выключена. PageURL — адрес лендинга, уходит в комментарий сделки.
type CRMConfig struct {
	URL     string
	APIKey  string
	PageURL string
}

func New(pool *pgxpool.Pool, tx db.Transactor, publisher event.Publisher, crm CRMConfig) *Module {
	repo := demorequestspostgres.NewRepository(pool)
	var client demorequestsport.CRMClient
	if c := demorequestscrm.New(crm.URL, crm.APIKey); c != nil {
		client = c
	}
	return &Module{
		Command: demorequestscommand.NewService(repo, tx, demorequestspublisher.New(publisher), client, crm.PageURL),
		Query:   demorequestsquery.NewService(repo),
	}
}

func (m *Module) RegisterPublicRoutes(r chi.Router, limit func(http.Handler) http.Handler) {
	demorequestshttp.RegisterPublicRoutes(r, m.Command, limit)
}

func (m *Module) RegisterAdminRoutes(r chi.Router, canManage func(http.Handler) http.Handler) {
	demorequestshttp.RegisterAdminRoutes(r, m.Command, m.Query, canManage)
}

// RegisterConsumers — отправка новых заявок в CRM (worker).
func (m *Module) RegisterConsumers(ctx context.Context, br *broker.Broker, pool *pgxpool.Pool) error {
	return demorequestsconsumer.SubscribeAll(ctx, br, pool, m.Command)
}
