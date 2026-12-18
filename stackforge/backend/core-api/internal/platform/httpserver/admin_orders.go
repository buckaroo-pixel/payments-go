package httpserver

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/auth"
	ordersdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/orders/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/pagination"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/composition"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/httpx"
)

// adminOrderDTO — заказ на экране администратора: покупатель и курс подписаны.
type adminOrderDTO struct {
	ID          int64      `json:"id"`
	Status      string     `json:"status"`
	AmountRub   int        `json:"amount_rub"`
	Provider    string     `json:"provider"`
	ProviderRef string     `json:"provider_ref,omitempty"`
	CourseID    int64      `json:"course_id"`
	CourseTitle string     `json:"course_title"`
	UserID      int64      `json:"user_id,omitempty"` // нет — аккаунт покупателя удалён
	Nickname    string     `json:"nickname,omitempty"`
	Name        string     `json:"name,omitempty"`
	Email       string     `json:"email,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
	PaidAt      *time.Time `json:"paid_at,omitempty"`
	CanConfirm  bool       `json:"can_confirm"`
	CanCancel   bool       `json:"can_cancel"`
}

type orderStatDTO struct {
	Count     int   `json:"count"`
	AmountRub int64 `json:"amount_rub"`
}

// adminOrdersPage — страница заказов + сводка по статусам за всё время (не зависит
// от фильтра: «сколько всего ждёт оплаты» нужно видеть всегда).
type adminOrdersPage struct {
	pagination.Page[adminOrderDTO]
	Summary map[string]orderStatDTO `json:"summary"`
}

// registerAdminOrderRoutes монтирует экран заказов администратора. Составной:
// заказы (orders) подписываются покупателем (users) и курсом (courses).
func registerAdminOrderRoutes(r chi.Router, svc *composition.Services, canManage func(http.Handler) http.Handler) {
	r.With(canManage).Get("/admin/orders", handleAdminOrders(svc))
	r.With(canManage).Post("/admin/orders/{id}/confirm", handleAdminOrderAction(svc, true))
	r.With(canManage).Post("/admin/orders/{id}/cancel", handleAdminOrderAction(svc, false))
}

// handleAdminOrders — GET /admin/orders?status=&q=&course_id=&limit=&cursor=. q — номер
// заказа, ник или почта покупателя. Неверный статус — 400; q, не нашедший человека, —
// пустая страница, а не ошибка.
func handleAdminOrders(svc *composition.Services) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		params := pagination.ParseParams(r)
		var f ordersdomain.Filter
		if s := r.URL.Query().Get("status"); s != "" {
			if !ordersdomain.ValidStatus(s) {
				httpx.WriteError(w, apperr.Invalid("неизвестный статус заказа"))
				return
			}
			f.Status = ordersdomain.Status(s)
		}
		if s := r.URL.Query().Get("course_id"); s != "" {
			id, err := strconv.ParseInt(s, 10, 64)
			if err != nil || id <= 0 {
				httpx.WriteError(w, apperr.Invalid("неверный курс"))
				return
			}
			f.CourseID = id
		}
		empty := false
		if q := strings.TrimSpace(strings.TrimPrefix(r.URL.Query().Get("q"), "#")); q != "" {
			if id, err := strconv.ParseInt(q, 10, 64); err == nil && id > 0 {
				f.OrderID = id
			} else {
				u, err := svc.Users.Query.GetByLogin(ctx, q)
				if err != nil && !apperr.IsNotFound(err) {
					httpx.WriteError(w, err)
					return
				}
				if u == nil {
					empty = true
				} else {
					f.UserID = u.ID()
				}
			}
		}

		page := adminOrdersPage{Page: pagination.NewPage[adminOrderDTO](nil, params, 0), Summary: map[string]orderStatDTO{}}
		sum, err := svc.Orders.Query.Summary(ctx)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		for _, st := range []ordersdomain.Status{ordersdomain.StatusPending, ordersdomain.StatusPaid, ordersdomain.StatusFailed, ordersdomain.StatusCanceled} {
			page.Summary[string(st)] = orderStatDTO{Count: sum[st].Count, AmountRub: sum[st].AmountRub}
		}
		if empty {
			httpx.WriteJSON(w, http.StatusOK, page)
			return
		}

		orders, total, err := svc.Orders.Query.List(ctx, f, params.Cursor, params.Limit)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		items, err := adminOrderDTOs(r, svc, orders)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		page.Page = pagination.NewPage(items, params, total)
		if len(orders) == params.Limit {
			page.NextCursor = orders[len(orders)-1].ID()
		}
		httpx.WriteJSON(w, http.StatusOK, page)
	}
}

// adminOrderDTOs подписывает покупателей и курсы страницы двумя запросами.
func adminOrderDTOs(r *http.Request, svc *composition.Services, orders []*ordersdomain.Order) ([]adminOrderDTO, error) {
	ctx := r.Context()
	userIDs := make([]int64, 0, len(orders))
	seenUser := map[int64]bool{}
	for _, o := range orders {
		if o.UserID() != 0 && !seenUser[o.UserID()] {
			seenUser[o.UserID()] = true
			userIDs = append(userIDs, o.UserID())
		}
	}
	users, err := svc.Users.Query.GetMany(ctx, userIDs)
	if err != nil {
		return nil, err
	}
	byUser := make(map[int64]int, len(users))
	for i, u := range users {
		byUser[u.ID()] = i
	}
	titles := map[int64]string{}
	out := make([]adminOrderDTO, 0, len(orders))
	for _, o := range orders {
		title, ok := titles[o.CourseID()]
		if !ok {
			if c, err := svc.Courses.Query.Get(ctx, o.CourseID()); err == nil && c != nil {
				title = c.Title()
			}
			titles[o.CourseID()] = title
		}
		d := adminOrderDTO{
			ID: o.ID(), Status: string(o.Status()), AmountRub: o.AmountRub(), Provider: o.Provider(), ProviderRef: o.ProviderRef(),
			CourseID: o.CourseID(), CourseTitle: title, UserID: o.UserID(), CreatedAt: o.CreatedAt(), PaidAt: o.PaidAt(),
			CanConfirm: o.CanConfirmManually(), CanCancel: o.Status() == ordersdomain.StatusPending,
		}
		if i, ok := byUser[o.UserID()]; ok {
			u := users[i]
			d.Nickname, d.Name, d.Email = u.Nickname(), strings.TrimSpace(u.FirstName()+" "+u.LastName()), u.Email()
		}
		out = append(out, d)
	}
	return out, nil
}

// handleAdminOrderAction — подтвердить вручную (confirm) или отменить (cancel) заказ.
func handleAdminOrderAction(svc *composition.Services, confirm bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := httpx.ParseIDParam(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		adminID, err := auth.CurrentUserID(r.Context())
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		var o *ordersdomain.Order
		if confirm {
			o, err = svc.Orders.Command.ConfirmManually(r.Context(), adminID, id)
		} else {
			o, err = svc.Orders.Command.Cancel(r.Context(), adminID, id)
		}
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		items, err := adminOrderDTOs(r, svc, []*ordersdomain.Order{o})
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, items[0])
	}
}
