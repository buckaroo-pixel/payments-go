// Package http — HTTP-адаптер bugreports: отправка репорта пользователем и
// список со сменой статуса для админа.
package http

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	bugreportscommand "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/bugreports/application/command"
	bugreportsquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/bugreports/application/query"
	bugreportsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/bugreports/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/pagination"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/httpx"
)

type DTO struct {
	ID        int64     `json:"id"`
	Body      string    `json:"body"`
	PagePath  string    `json:"page_path"`
	UserAgent string    `json:"user_agent"`
	State     string    `json:"state"`
	Nickname  string    `json:"nickname"`
	Email     string    `json:"email"`
	CreatedAt time.Time `json:"created_at"`
}

func newDTO(i bugreportsdomain.Item) DTO {
	r := i.Report
	return DTO{ID: r.ID(), Body: r.Body(), PagePath: r.PagePath(), UserAgent: r.UserAgent(), State: r.State(),
		Nickname: i.Nickname, Email: i.Email, CreatedAt: r.CreatedAt()}
}

// RegisterRoutes: POST /bug-reports — любой вошедший (limit — лимит по
// пользователю снаружи), список и статус — canManage (admin).
func RegisterRoutes(r chi.Router, cmd *bugreportscommand.Service, qry *bugreportsquery.Service, limit, canManage func(http.Handler) http.Handler) {
	r.With(limit).Post("/bug-reports", handleCreate(cmd))
	r.With(canManage).Get("/admin/bug-reports", handleList(qry))
	r.With(canManage).Patch("/admin/bug-reports/{id}", handleSetState(cmd))
}

func handleCreate(cmd *bugreportscommand.Service) http.HandlerFunc {
	type request struct {
		Body      string `json:"body"`
		PagePath  string `json:"page_path"`
		UserAgent string `json:"user_agent"`
	}
	return func(w http.ResponseWriter, r *http.Request) {
		userID, ok := httpx.RequireCurrentUserID(w, r)
		if !ok {
			return
		}
		var req request
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			httpx.WriteError(w, apperr.Invalid("невалидный JSON"))
			return
		}
		if _, err := cmd.Create(r.Context(), userID, req.Body, req.PagePath, req.UserAgent); err != nil {
			httpx.WriteError(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusCreated, map[string]string{"status": "ok"})
	}
}

func handleList(qry *bugreportsquery.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		params := pagination.ParseParams(r)
		list, total, err := qry.List(r.Context(), r.URL.Query().Get("state"), params.Limit, params.Cursor)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		items := make([]DTO, len(list))
		for i, it := range list {
			items[i] = newDTO(it)
		}
		page := pagination.NewPage(items, params, total)
		if len(list) == params.Limit {
			page.NextCursor = list[len(list)-1].Report.ID()
		}
		httpx.WriteJSON(w, http.StatusOK, page)
	}
}

func handleSetState(cmd *bugreportscommand.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := httpx.ParseIDParam(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		var req struct {
			State string `json:"state"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			httpx.WriteError(w, apperr.Invalid("невалидный JSON"))
			return
		}
		b, err := cmd.SetState(r.Context(), id, req.State)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, newDTO(bugreportsdomain.Item{Report: b}))
	}
}
