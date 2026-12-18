// Package orders — покупка платформенных курсов: заказы, страница оплаты у
// платёжного провайдера и webhook. Провайдер подключается конфигурацией
// (internal/platform/payments); без него оплата выключена, а платный курс
// открывает администратор. Модуль листовой: курсы, записи и пользователей читает
// через свои порты (мосты — в platform/composition/bridge).
package orders

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	ordershttp "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/orders/adapters/in/http"
	orderspostgres "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/orders/adapters/out/postgres"
	orderspublisher "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/orders/adapters/out/publisher"
	orderscommand "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/orders/application/command"
	ordersport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/orders/application/port"
	ordersquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/orders/application/query"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/event"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/payments"
)

// Module — собранный модуль orders.
type Module struct {
	Command *orderscommand.Service
	Query   *ordersquery.Service
	gateway payments.Provider
}

// New собирает модуль. gateway — nil, если оплата не подключена.
func New(pool *pgxpool.Pool, tx db.Transactor, publisher event.Publisher, gateway payments.Provider,
	courses ordersport.CourseReader, enroller ordersport.Enroller, users ordersport.UserReader, webPublicURL string) *Module {
	repo := orderspostgres.NewRepository(pool)
	return &Module{
		Command: orderscommand.NewService(repo, tx, orderspublisher.New(publisher), gateway, courses, enroller, users, webPublicURL),
		Query:   ordersquery.NewService(repo),
		gateway: gateway,
	}
}

// Enabled — подключён ли приём оплаты.
func (m *Module) Enabled() bool { return m.Command.Enabled() }

func (m *Module) RegisterRoutes(r chi.Router) {
	ordershttp.RegisterRoutes(r, m.Command, m.Query)
}

func (m *Module) RegisterPublicRoutes(r chi.Router, limit func(http.Handler) http.Handler) {
	ordershttp.RegisterPublicRoutes(r, m.Command, m.gateway, limit)
}
