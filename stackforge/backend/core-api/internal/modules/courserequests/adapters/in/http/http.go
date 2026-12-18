// Package http — HTTP-адаптер courserequests.
package http

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/auth"
	crcommand "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/courserequests/application/command"
	crquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/courserequests/application/query"
	crdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/courserequests/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/pagination"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/httpx"
)

type DTO struct {
	ID          int64     `json:"id"`
	GroupID     int64     `json:"group_id"`
	GroupName   string    `json:"group_name"`
	CourseID    int64     `json:"course_id"`
	CourseTitle string    `json:"course_title"`
	Author      string    `json:"author"`
	Body        string    `json:"body"`
	State       string    `json:"state"`
	ClaimedBy   string    `json:"claimed_by,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
}

func dtos(list []crquery.View) []DTO {
	out := make([]DTO, len(list))
	for i, v := range list {
		out[i] = DTO{ID: v.ID, GroupID: v.GroupID, GroupName: v.GroupName, CourseID: v.CourseID, CourseTitle: v.CourseTitle,
			Author: v.Author, Body: v.Body, State: v.State, ClaimedBy: v.ClaimedBy, CreatedAt: v.CreatedAt}
	}
	return out
}

// RegisterRoutes: canView (teacher+admin) — заявки своего потока; canManage
// (admin) — общий список и смена состояния.
func RegisterRoutes(r chi.Router, cmd *crcommand.Service, qry *crquery.Service, canManage, canView func(http.Handler) http.Handler) {
	r.With(canView).Post("/groups/{id}/course-requests", handleCreate(cmd))
	r.With(canView).Get("/groups/{id}/course-requests", handleListByGroup(qry))
	r.With(canManage).Get("/admin/course-requests", handleListAll(qry))
	r.With(canManage).Post("/admin/course-requests/{id}/claim", handleClaim(cmd))
	r.With(canManage).Post("/admin/course-requests/{id}/close", handleClose(cmd))
}

func actor(r *http.Request) (int64, bool, error) {
	id, err := auth.CurrentUserID(r.Context())
	if err != nil {
		return 0, false, err
	}
	claims, _ := auth.ClaimsFromContext(r.Context())
	return id, claims.HasRole("admin"), nil
}

type createRequest struct {
	Text string `json:"text"`
}

func handleCreate(cmd *crcommand.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		gid, err := httpx.ParseIDParam(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		var req createRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			httpx.WriteError(w, apperr.Invalid("невалидный JSON"))
			return
		}
		id, admin, err := actor(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		if _, err := cmd.Create(r.Context(), id, admin, gid, req.Text); err != nil {
			httpx.WriteError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func handleListByGroup(qry *crquery.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		gid, err := httpx.ParseIDParam(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		id, admin, err := actor(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		params := pagination.ParseParams(r)
		list, total, err := qry.ListByGroup(r.Context(), id, admin, gid, crdomain.State(r.URL.Query().Get("state")), params.Limit, params.Cursor)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, newPage(list, params, total))
	}
}

// handleListAll — заявки всех потоков для admin: ?state= и limit/cursor.
func handleListAll(qry *crquery.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		params := pagination.ParseParams(r)
		list, total, err := qry.ListAll(r.Context(), crdomain.State(r.URL.Query().Get("state")), params.Limit, params.Cursor)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, newPage(list, params, total))
	}
}

// newPage — общий конверт страницы заявок; курсор — id последней, если
// страница полная.
func newPage(list []crquery.View, params pagination.Params, total int) pagination.Page[DTO] {
	page := pagination.NewPage(dtos(list), params, total)
	if len(list) == params.Limit {
		page.NextCursor = list[len(list)-1].ID
	}
	return page
}

func handleClaim(cmd *crcommand.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		rid, err := httpx.ParseIDParam(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		id, _, err := actor(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		if err := cmd.Claim(r.Context(), id, rid); err != nil {
			httpx.WriteError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func handleClose(cmd *crcommand.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		rid, err := httpx.ParseIDParam(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		if err := cmd.Close(r.Context(), rid); err != nil {
			httpx.WriteError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}
