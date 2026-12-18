// Package groups — модуль потоков: собирает репозиторий и command/query-сервисы,
// регистрирует HTTP-маршруты. Публикатора событий у модуля нет — поток не
// издаёт и не потребляет доменные события (Wave 1).
package groups

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	groupshttp "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/groups/adapters/in/http"
	groupspostgres "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/groups/adapters/out/postgres"
	groupsscheduler "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/groups/adapters/out/scheduler"
	groupscommand "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/groups/application/command"
	groupsport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/groups/application/port"
	groupsquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/groups/application/query"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
)

// Module — собранный модуль groups.
type Module struct {
	Command *groupscommand.Service
	Query   *groupsquery.Service
}

// New строит модуль поверх Postgres, courses, enrollment, users, tasks,
// submissions и notifications (доставка заметки преподавателя, см.
// application/command.SendNote).
func New(
	pool *pgxpool.Pool, tx db.Transactor,
	courses groupsport.CourseReader, users groupsport.UserReader, enrollment groupsport.EnrollmentReader,
	tasks groupsport.TaskIDsReader, submissions groupsport.SubmissionsReader, notifications groupsport.NotificationSender,
	content groupsport.CourseContentReader,
) *Module {
	repo := groupspostgres.NewRepository(pool)
	return &Module{
		Command: groupscommand.NewService(repo, tx, courses, enrollment, notifications, content, groupsscheduler.New()),
		Query:   groupsquery.NewService(repo, courses, users, enrollment, tasks, submissions, content),
	}
}

// RegisterRoutes монтирует HTTP-маршруты модуля. canManage — только admin
// (создание/удаление/смена владельца потока); canView — teacher+admin (свой
// ли поток — разбирает application-слой, см. adapters/in/http).
func (m *Module) RegisterRoutes(r chi.Router, canManage, canView func(http.Handler) http.Handler) {
	groupshttp.RegisterRoutes(r, m.Command, m.Query, canManage, canView)
}
