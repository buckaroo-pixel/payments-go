package http

import (
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	leaderboardquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/leaderboard/application/query"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/httpx"
)

const (
	defaultLimit = 20
	// maxLimit — потолок ?limit=: больше страницы лидерборд курса не
	// отдаёт, сколько бы ни попросили.
	maxLimit = 100
)

func RegisterRoutes(r chi.Router, qry *leaderboardquery.Service) {
	r.Get("/courses/{id}/leaderboard", handleTop(qry))
}

func handleTop(qry *leaderboardquery.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		courseID, err := httpx.ParseIDParam(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}

		limit := defaultLimit
		if v := r.URL.Query().Get("limit"); v != "" {
			if n, err := strconv.Atoi(v); err == nil && n > 0 {
				limit = min(n, maxLimit)
			}
		}

		entries, err := qry.Top(r.Context(), courseID, limit)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, entries)
	}
}
