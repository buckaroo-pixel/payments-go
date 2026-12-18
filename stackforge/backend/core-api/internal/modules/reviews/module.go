// Package reviews — отзывы и оценки студентов о платформенных курсах. Модуль
// листовой: курсы, записи и пользователей читает через свои порты (мосты — в
// platform/composition/bridge).
package reviews

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	reviewshttp "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/reviews/adapters/in/http"
	reviewspostgres "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/reviews/adapters/out/postgres"
	reviewscommand "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/reviews/application/command"
	reviewsport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/reviews/application/port"
	reviewsquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/reviews/application/query"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
)

// Module — собранный модуль reviews.
type Module struct {
	Command *reviewscommand.Service
	Query   *reviewsquery.Service
}

func New(pool *pgxpool.Pool, tx db.Transactor, courses reviewsport.CourseReader, enrollments reviewsport.EnrollmentReader, users reviewsport.UserReader) *Module {
	repo := reviewspostgres.NewRepository(pool)
	return &Module{
		Command: reviewscommand.NewService(repo, tx, courses, enrollments),
		Query:   reviewsquery.NewService(repo, users),
	}
}

func (m *Module) RegisterRoutes(r chi.Router, canModerate func(http.Handler) http.Handler) {
	reviewshttp.RegisterRoutes(r, m.Command, m.Query, canModerate)
}
