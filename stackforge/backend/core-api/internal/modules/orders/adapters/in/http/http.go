// Package http — HTTP-адаптер модуля orders: покупка курса, статус заказа и
// webhook платёжного провайдера.
package http

import (
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/auth"
	orderscommand "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/orders/application/command"
	ordersquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/orders/application/query"
	ordersdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/orders/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/httpx"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/payments"
)

// OrderDTO — заказ для показа покупателю.
type OrderDTO struct {
	ID          int64      `json:"id"`
	CourseID    int64      `json:"course_id"`
	AmountRub   int        `json:"amount_rub"`
	Status      string     `json:"status"`
	CheckoutURL string     `json:"checkout_url,omitempty"`
	PaidAt      *time.Time `json:"paid_at,omitempty"`
}

func NewOrderDTO(o *ordersdomain.Order) OrderDTO {
	d := OrderDTO{ID: o.ID(), CourseID: o.CourseID(), AmountRub: o.AmountRub(), Status: string(o.Status()), PaidAt: o.PaidAt()}
	// Адрес оплаты нужен, пока заказ открыт.
	if o.Status() == ordersdomain.StatusPending {
		d.CheckoutURL = o.CheckoutURL()
	}
	return d
}

// maxWebhookBody — потолок тела webhook (уведомления провайдеров — килобайты).
const maxWebhookBody = 1 << 20

// RegisterRoutes монтирует маршруты под входом (покупка и статус).
func RegisterRoutes(r chi.Router, cmd *orderscommand.Service, qry *ordersquery.Service) {
	r.Get("/payments/status", handleStatus(cmd))
	r.Post("/courses/{id}/purchase", handlePurchase(cmd))
	r.Get("/courses/{id}/order", handleLatest(qry))
	r.Post("/payments/dev/orders/{id}/complete", handleDevComplete(cmd))
}

// RegisterPublicRoutes монтирует webhook провайдера: без входа (его шлёт сам
// провайдер), доверие — по подписи, которую проверяет провайдер.
func RegisterPublicRoutes(r chi.Router, cmd *orderscommand.Service, gateway payments.Provider, limit func(http.Handler) http.Handler) {
	r.With(limit).Post("/payments/webhook", handleWebhook(cmd, gateway))
}

func handleStatus(cmd *orderscommand.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		httpx.WriteJSON(w, http.StatusOK, map[string]bool{"enabled": cmd.Enabled()})
	}
}

func handlePurchase(cmd *orderscommand.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		courseID, err := httpx.ParseIDParam(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		userID, err := auth.CurrentUserID(r.Context())
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		o, err := cmd.Purchase(r.Context(), userID, courseID)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, NewOrderDTO(o))
	}
}

// handleLatest — последний заказ текущего пользователя по курсу; 204, если покупки не было.
func handleLatest(qry *ordersquery.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		courseID, err := httpx.ParseIDParam(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		userID, err := auth.CurrentUserID(r.Context())
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		o, err := qry.Latest(r.Context(), userID, courseID)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		if o == nil {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, NewOrderDTO(o))
	}
}

// handleDevComplete — тестовая оплата своего заказа (только при PAYMENT_PROVIDER=dev).
func handleDevComplete(cmd *orderscommand.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		orderID, err := httpx.ParseIDParam(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		userID, err := auth.CurrentUserID(r.Context())
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		o, err := cmd.SimulatePaid(r.Context(), userID, orderID)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, NewOrderDTO(o))
	}
}

// handleWebhook — POST /payments/webhook: уведомление провайдера. Верная подпись и
// успешная обработка — 200; чужая подпись — 400; сбой обработки — 500 (провайдер
// повторит уведомление, а обработка идемпотентна). Событие «не про заказ» —
// 200, чтобы его не слали снова.
func handleWebhook(cmd *orderscommand.Service, gateway payments.Provider) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if gateway == nil {
			httpx.WriteError(w, apperr.Unavailable("приём оплаты не подключён"))
			return
		}
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxWebhookBody))
		if err != nil {
			httpx.WriteError(w, apperr.Invalid("не удалось прочитать запрос"))
			return
		}
		ev, err := gateway.ParseWebhook(r.Context(), r.Header, body)
		switch {
		case errors.Is(err, payments.ErrIgnoredEvent):
			w.WriteHeader(http.StatusOK)
			return
		case errors.Is(err, payments.ErrBadSignature):
			httpx.WriteError(w, apperr.Invalid("подпись не совпала"))
			return
		case err != nil:
			httpx.WriteError(w, err)
			return
		}
		if err := cmd.HandleEvent(r.Context(), ev); err != nil {
			httpx.WriteError(w, err)
			return
		}
		w.WriteHeader(http.StatusOK)
	}
}
