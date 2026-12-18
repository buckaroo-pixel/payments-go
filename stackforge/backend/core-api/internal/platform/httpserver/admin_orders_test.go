package httpserver

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	coursesdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/courses/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db/dbtest"
)

// Экран заказов: список с фильтрами (статус, поиск по номеру и нику), подписи
// покупателя и курса, сводка; ручное подтверждение записывает на курс и идемпотентно,
// оплаченный не отменяется, открытый отменяется.
func TestAdminOrders(t *testing.T) {
	svc, pool := opsServices(t)
	s := opsSeed{t: t, pool: pool, ctx: context.Background()}
	ctx := context.Background()

	course, err := svc.Courses.Command.Create(ctx, dbtest.Unique("ord"), "Платный курс", "", nil, "code_judge", coursesdomain.Offer{Audience: coursesdomain.AudiencePlatform, PriceRub: 1500})
	if err != nil {
		t.Fatal(err)
	}
	s.cleanup("courses", course.ID())
	if _, err := svc.Courses.Command.Publish(ctx, course.ID()); err != nil {
		t.Fatal(err)
	}
	buyer, other, admin := s.user(nil), s.user(nil), s.user(nil)
	mk := func(user int64, status string) int64 {
		id := s.id(`INSERT INTO core.orders (user_id, course_id, amount_rub, status, provider) VALUES ($1, $2, 1500, $3, 'dev') RETURNING id`, user, course.ID(), status)
		return id
	}
	pending, failed, paid := mk(buyer, "pending"), mk(buyer, "failed"), mk(other, "paid")
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM core.event_outbox WHERE name = 'orders.OrderPaid' AND payload->>'OrderID' = ANY($1)`, []string{itoa(pending), itoa(failed), itoa(paid)})
		_, _ = pool.Exec(context.Background(), `DELETE FROM core.orders WHERE course_id = $1`, course.ID())
	})

	list := func(query string) adminOrdersPage {
		rec := httptest.NewRecorder()
		handleAdminOrders(svc)(rec, httptest.NewRequest(http.MethodGet, "/admin/orders?"+query, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: %d %s", query, rec.Code, rec.Body)
		}
		var p adminOrdersPage
		if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
			t.Fatal(err)
		}
		return p
	}
	cid := "course_id=" + itoa(course.ID())
	if p := list(cid); len(p.Items) != 3 || p.TotalCount != 3 || p.Items[0].ID != paid || p.Items[0].CourseTitle != "Платный курс" || p.Items[0].Email == "" {
		t.Fatalf("список: %+v", p)
	}
	if p := list(cid + "&status=pending"); len(p.Items) != 1 || p.Items[0].ID != pending || !p.Items[0].CanCancel || !p.Items[0].CanConfirm {
		t.Fatalf("pending: %+v", p.Items)
	}
	if p := list(cid + "&q=" + itoa(failed)); len(p.Items) != 1 || p.Items[0].ID != failed {
		t.Fatalf("поиск по номеру: %+v", p.Items)
	}
	nick := list(cid).Items[2].Nickname // старейший — buyer
	if p := list(cid + "&q=" + nick); len(p.Items) != 2 {
		t.Fatalf("поиск по нику %q: %d", nick, len(p.Items))
	}
	if p := list(cid + "&q=нет_такого_ника"); len(p.Items) != 0 || p.TotalCount != 0 {
		t.Fatalf("неизвестный покупатель: %+v", p)
	}
	if p := list(cid + "&limit=2"); len(p.Items) != 2 || p.NextCursor == 0 {
		t.Fatalf("страница: %+v", p)
	}
	if p := list(cid); p.Summary["paid"].Count < 1 || p.Summary["paid"].AmountRub < 1500 {
		t.Fatalf("сводка: %+v", p.Summary)
	}
	rec := httptest.NewRecorder()
	handleAdminOrders(svc)(rec, httptest.NewRequest(http.MethodGet, "/admin/orders?status=bogus", nil))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("неверный статус: %d", rec.Code)
	}

	// Ручное подтверждение: неоплаченный → оплачен, покупатель записан; повтор ничего не ломает.
	o, err := svc.Orders.Command.ConfirmManually(ctx, admin, failed)
	if err != nil || o.Status() != "paid" || o.PaidAt() == nil {
		t.Fatalf("подтверждение: %v %v", o, err)
	}
	enrolled, _ := svc.Enrollment.Query.Enrolled(ctx, buyer, course.ID())
	if !enrolled {
		t.Fatal("после подтверждения покупатель должен быть записан")
	}
	if _, err := svc.Orders.Command.ConfirmManually(ctx, admin, failed); err != nil {
		t.Fatalf("повтор подтверждения: %v", err)
	}
	var queued int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM core.event_outbox WHERE name = 'orders.OrderPaid' AND payload->>'OrderID' = $1`, itoa(failed)).Scan(&queued)
	if queued != 1 {
		t.Fatalf("OrderPaid опубликован %d раз, ожидали 1", queued)
	}
	// Отмена: оплаченный — нет, открытый — да, повтор — не ошибка.
	if _, err := svc.Orders.Command.Cancel(ctx, admin, paid); err == nil {
		t.Fatal("оплаченный заказ не должен отменяться")
	}
	if o, err := svc.Orders.Command.Cancel(ctx, admin, pending); err != nil || o.Status() != "canceled" {
		t.Fatalf("отмена: %v %v", o, err)
	}
	if _, err := svc.Orders.Command.Cancel(ctx, admin, pending); err != nil {
		t.Fatalf("повторная отмена: %v", err)
	}
	if _, err := svc.Orders.Command.ConfirmManually(ctx, admin, 99999999); err == nil {
		t.Fatal("неизвестный заказ — ошибка")
	}
}
