// Package notifications — модуль уведомлений («колокольчик»): собирает свой
// репозиторий и command/query-сервисы, регистрирует HTTP-маршруты и
// подписку на события, превращаемые в уведомления.
package notifications

import (
	"context"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	goredis "github.com/redis/go-redis/v9"

	notificationsconsumer "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/notifications/adapters/in/consumer"
	notificationshttp "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/notifications/adapters/in/http"
	notificationspostgres "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/notifications/adapters/out/postgres"
	notificationspublisher "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/notifications/adapters/out/publisher"
	notificationsredis "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/notifications/adapters/out/redis"
	notificationsscheduler "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/notifications/adapters/out/scheduler"
	notificationscommand "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/notifications/application/command"
	notificationsport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/notifications/application/port"
	notificationsquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/notifications/application/query"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/broker"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/event"
)

// Module — собранный модуль notifications.
type Module struct {
	Command *notificationscommand.Service
	Query   *notificationsquery.Service

	reminders       notificationsport.ReminderAudience
	emailConfigured bool
	courses         notificationsport.CourseReader
	tasks           notificationsport.TaskReader
	users           notificationsport.UserReader
}

// New строит модуль поверх Postgres; Redis — только канал сигналов для
// мгновенного обновления колокольчика.
// publisher — события канала почты; mailer — отправка писем (emailConfigured — задан ли
// SMTP: без него письма не уходят, и экран настроек говорит об этом); webURL —
// публичный адрес сайта для ссылок в письмах.
func New(pool *pgxpool.Pool, tx db.Transactor, redisClient *goredis.Client, courses notificationsport.CourseReader, tasks notificationsport.TaskReader, users notificationsport.UserReader,
	publisher event.Publisher, mailerClient notificationsport.Mailer, emailConfigured bool, webURL string) *Module {
	repo := notificationspostgres.NewRepository(pool)
	signals := notificationsredis.NewSignaler(redisClient)
	return &Module{
		Command: notificationscommand.NewService(repo, tx, signals, notificationspublisher.New(publisher), mailerClient, users, notificationsscheduler.New(), webURL),
		Query:   notificationsquery.NewService(repo, signals),
		courses: courses, tasks: tasks, users: users, emailConfigured: emailConfigured,
	}
}

// RegisterRoutes монтирует HTTP-маршруты модуля.
func (m *Module) RegisterRoutes(r chi.Router) {
	notificationshttp.RegisterRoutes(r, m.Command, m.Query, m.emailConfigured)
}

// SetReminderAudience подключает определение получателей напоминаний по расписанию
// потока. Задаётся после сборки groups (groups сам зависит от notifications — заметка
// преподавателя), до RegisterConsumers; без него напоминания не доставляются.
func (m *Module) SetReminderAudience(a notificationsport.ReminderAudience) { m.reminders = a }

// RegisterConsumers подписывает модуль на доменные события.
func (m *Module) RegisterConsumers(ctx context.Context, br *broker.Broker, pool *pgxpool.Pool,
) error {
	if err := notificationsconsumer.SubscribeAll(ctx, br, pool, m.Command, m.courses, m.tasks, m.users, m.reminders); err != nil {
		return err
	}
	// Канал почты — отдельный подписчик со своей очередью.
	return notificationsconsumer.SubscribeEmails(ctx, br, pool, m.Command)
}
