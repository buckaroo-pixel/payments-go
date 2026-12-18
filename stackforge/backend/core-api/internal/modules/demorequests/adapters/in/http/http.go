// Package http — HTTP-адаптер demorequests: публичная форма лендинга и
// список заявок для админа.
package http

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	demorequestscommand "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/demorequests/application/command"
	demorequestsport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/demorequests/application/port"
	demorequestsquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/demorequests/application/query"
	demorequestsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/demorequests/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/pagination"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/httpx"
)

type DTO struct {
	ID          int64     `json:"id"`
	Institution string    `json:"institution"`
	ContactName string    `json:"contact_name"`
	Email       string    `json:"email"`
	Phone       string    `json:"phone"`
	Comment     string    `json:"comment"`
	State       string    `json:"state"`
	CreatedAt   time.Time `json:"created_at"`
	// CRM: in_crm — сделка создана (crm_deal_id), crm_error — последняя
	// ошибка отправки (пусто — не было).
	InCRM     bool       `json:"in_crm"`
	CRMDealID string     `json:"crm_deal_id,omitempty"`
	CRMSentAt *time.Time `json:"crm_sent_at,omitempty"`
	CRMError  string     `json:"crm_error"`
}

func newDTO(r *demorequestsdomain.DemoRequest) DTO {
	return DTO{ID: r.ID(), Institution: r.Institution(), ContactName: r.ContactName(), Email: r.Email(),
		Phone: r.Phone(), Comment: r.Comment(), State: r.State(), CreatedAt: r.CreatedAt(),
		InCRM: r.InCRM(), CRMDealID: r.CRMDealID(), CRMSentAt: r.CRMSyncedAt(), CRMError: r.CRMError()}
}

// RegisterPublicRoutes — POST /demo-requests вне авторизации; limit —
// лимит по IP снаружи (форма публичная и создаёт данные).
func RegisterPublicRoutes(r chi.Router, cmd *demorequestscommand.Service, limit func(http.Handler) http.Handler) {
	r.With(limit).Post("/demo-requests", handleCreate(cmd))
}

// RegisterAdminRoutes — список и статус заявок, только admin.
func RegisterAdminRoutes(r chi.Router, cmd *demorequestscommand.Service, qry *demorequestsquery.Service, canManage func(http.Handler) http.Handler) {
	r.With(canManage).Get("/admin/demo-requests", handleList(qry))
	r.With(canManage).Patch("/admin/demo-requests/{id}", handleSetState(cmd))
	r.With(canManage).Post("/admin/demo-requests/{id}/crm", handleSendToCRM(cmd))
}

// handleSendToCRM — ручная отправка (повтор после ошибки) из админки.
// Уже отправленную заявку повторно не шлёт — возвращает как есть.
func handleSendToCRM(cmd *demorequestscommand.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := httpx.ParseIDParam(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		d, err := cmd.SendToCRM(r.Context(), id)
		switch {
		case errors.Is(err, demorequestsport.ErrCRMNotConfigured):
			httpx.WriteError(w, apperr.Invalid("отправка в CRM не настроена: нужны CRM_URL и CRM_API_KEY"))
			return
		case errors.Is(err, demorequestsport.ErrCRMSendInProgress):
			httpx.WriteError(w, err)
			return
		case err != nil && d == nil:
			httpx.WriteError(w, err)
			return
		case err != nil:
			// Ошибка уже записана в заявку — отдаём её в теле, экран её покажет.
			httpx.WriteJSON(w, http.StatusBadGateway, newDTO(d))
			return
		}
		httpx.WriteJSON(w, http.StatusOK, newDTO(d))
	}
}

type createRequest struct {
	Institution string `json:"institution"`
	ContactName string `json:"contact_name"`
	Email       string `json:"email"`
	Phone       string `json:"phone"`
	Comment     string `json:"comment"`
	// Website — поле-ловушка для ботов: в форме оно скрыто, человек его не
	// заполняет. Заполнено — отвечаем как обычно, но ничего не сохраняем.
	Website string `json:"website"`
}

func handleCreate(cmd *demorequestscommand.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req createRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			httpx.WriteError(w, apperr.Invalid("невалидный JSON"))
			return
		}
		if req.Website != "" {
			httpx.WriteJSON(w, http.StatusCreated, map[string]string{"status": "ok"})
			return
		}
		if _, err := cmd.Create(r.Context(), req.Institution, req.ContactName, req.Email, req.Phone, req.Comment); err != nil {
			httpx.WriteError(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusCreated, map[string]string{"status": "ok"})
	}
}

// handleList — страница заявок для админа: ?state= и limit/cursor.
func handleList(qry *demorequestsquery.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		params := pagination.ParseParams(r)
		list, total, err := qry.List(r.Context(), r.URL.Query().Get("state"), params.Limit, params.Cursor)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		items := make([]DTO, len(list))
		for i, d := range list {
			items[i] = newDTO(d)
		}
		page := pagination.NewPage(items, params, total)
		if len(list) == params.Limit {
			page.NextCursor = list[len(list)-1].ID()
		}
		httpx.WriteJSON(w, http.StatusOK, page)
	}
}

func handleSetState(cmd *demorequestscommand.Service) http.HandlerFunc {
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
		d, err := cmd.SetState(r.Context(), id, req.State)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, newDTO(d))
	}
}
