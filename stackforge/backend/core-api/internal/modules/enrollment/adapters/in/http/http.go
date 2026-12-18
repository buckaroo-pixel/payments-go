// Package http — HTTP-адаптер модуля enrollment. Только query.Service:
// Enroll/RecomputeProgress (command) вызываются другими модулями
// (invites/submissions), а не выставлены как собственные HTTP-эндпоинты.
package http

import (
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/scope"
	"net/http"

	"github.com/go-chi/chi/v5"

	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/auth"
	enrollmentquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/enrollment/application/query"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/pagination"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/httpx"
)

// RegisterRoutes монтирует HTTP-адаптер модуля. canGradeAndView — ролевой
// гейт (teacher/admin) для ростера курса, приходит от композиционного
// корня.
func RegisterRoutes(r chi.Router, qry *enrollmentquery.Service, canGradeAndView func(http.Handler) http.Handler) {
	r.Get("/me/enrollments", handleMyEnrollments(qry))
	r.With(canGradeAndView).Get("/courses/{id}/enrollments", handleCourseRoster(qry))
}

func handleMyEnrollments(qry *enrollmentquery.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, err := auth.CurrentUserID(r.Context())
		if err != nil {
			httpx.WriteJSONError(w, http.StatusInternalServerError, "нет claims в контексте")
			return
		}

		list, err := qry.ListByUser(r.Context(), userID)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, list)
	}
}

// handleCourseRoster отдаёт список записанных на курс студентов — для
// преподавателя/админа. Пагинирован: у популярного курса ростер может стать
// большим, в отличие от "мои курсы" одного студента.
func handleCourseRoster(qry *enrollmentquery.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		courseID, err := httpx.ParseIDParam(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}

		params := pagination.ParseParams(r)
		roster, total, err := qry.ListByCourse(r.Context(), courseID, scope.From(r.Context()), params.Limit, params.Cursor)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		page := pagination.NewPage(roster, params, total)
		if len(roster) == params.Limit {
			page.NextCursor = roster[len(roster)-1].ID
		}
		httpx.WriteJSON(w, http.StatusOK, page)
	}
}
