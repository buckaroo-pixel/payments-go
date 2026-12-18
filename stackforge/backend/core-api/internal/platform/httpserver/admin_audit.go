package httpserver

import (
	"net/http"
	"strconv"

	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/pagination"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/adminaudit"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/httpx"
)

// handleAdminAuditLog — GET /admin/audit-log?section=&actor_id=&limit=&cursor=:
// журнал действий администраторов, новые сверху. Неверный section/actor_id — 400.
func handleAdminAuditLog(log *adminaudit.Log) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		params := pagination.ParseParams(r)
		var f adminaudit.Filter
		if s := r.URL.Query().Get("section"); s != "" {
			if !adminaudit.Sections[s] {
				httpx.WriteError(w, apperr.Invalid("неизвестный раздел журнала"))
				return
			}
			f.Section = s
		}
		if s := r.URL.Query().Get("actor_id"); s != "" {
			id, err := strconv.ParseInt(s, 10, 64)
			if err != nil || id <= 0 {
				httpx.WriteError(w, apperr.Invalid("неверный администратор"))
				return
			}
			f.ActorID = id
		}
		entries, total, err := log.List(r.Context(), f, params.Cursor, params.Limit)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		page := pagination.NewPage(entries, params, total)
		if len(entries) == params.Limit {
			page.NextCursor = entries[len(entries)-1].ID
		}
		httpx.WriteJSON(w, http.StatusOK, page)
	}
}
