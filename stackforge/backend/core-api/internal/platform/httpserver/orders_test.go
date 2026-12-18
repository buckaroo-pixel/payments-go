package httpserver

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/redis/go-redis/v9"

	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/auth"
	coursesdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/courses/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/composition"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/config"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db/dbtest"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/payments"
)

// Покупка платного курса: без провайдера — 503 и платный курс открывает админ; с
// провайдером — заказ с адресом оплаты (повтор отдаёт тот же), webhook с неверной
// подписью отклоняется, несовпавшая сумма доступа не даёт, верная оплата записывает
// ровно один раз (повторы webhook безвредны), курс с заказами не удаляется.
func TestPurchaseFlow(t *testing.T) {
	_, pool := opsServices(t)
	s := opsSeed{t: t, pool: pool, ctx: context.Background()}
	ctx := context.Background()
	rdb := redis.NewClient(&redis.Options{Addr: "127.0.0.1:1"})
	t.Cleanup(func() { _ = rdb.Close() })

	build := func(provider string) *composition.Services {
		return composition.Build(&config.Config{
			WebPublicURL: "http://web.test",
			Payments:     payments.Config{Provider: provider, WebhookSecret: "whsec"},
		}, pool, rdb)
	}
	off, on := build(""), build("dev")

	course, err := on.Courses.Command.Create(ctx, dbtest.Unique("buy"), "Платный курс", "", nil, "code_judge",
		coursesdomain.Offer{Audience: coursesdomain.AudiencePlatform, PriceRub: 4900})
	if err != nil {
		t.Fatal(err)
	}
	// Заказ держит курс (RESTRICT): чистим сначала заказы.
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM core.orders WHERE course_id = $1`, course.ID())
		_, _ = pool.Exec(context.Background(), `DELETE FROM core.courses WHERE id = $1`, course.ID())
	})
	course, err = on.Courses.Command.Publish(ctx, course.ID()) // опубликованный агрегат — для enrollMode
	if err != nil {
		t.Fatal(err)
	}
	free, _ := on.Courses.Command.Create(ctx, dbtest.Unique("free"), "Бесплатный", "", nil, "code_judge", coursesdomain.Offer{Audience: coursesdomain.AudiencePlatform})
	s.cleanup("courses", free.ID())
	_, _ = on.Courses.Command.Publish(ctx, free.ID())

	student := s.user(nil)
	authSvc := auth.NewService("test-secret", nil)
	token, _, _ := authSvc.IssueAccessToken(student, "buyer@example.com", true, "student")

	router := func(svc *composition.Services) http.Handler {
		r := chi.NewRouter()
		svc.Orders.RegisterPublicRoutes(r, func(next http.Handler) http.Handler { return next })
		r.Group(func(r chi.Router) {
			r.Use(authSvc.Middleware)
			svc.Orders.RegisterRoutes(r)
		})
		return r
	}
	call := func(h http.Handler, method, path, body string, hdr map[string]string) (int, []byte) {
		t.Helper()
		req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
		req.Header.Set("Authorization", "Bearer "+token)
		for k, v := range hdr {
			req.Header.Set(k, v)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code, rec.Body.Bytes()
	}
	cid := strconv.FormatInt(course.ID(), 10)

	// --- Без провайдера оплата выключена.
	hOff, hOn := router(off), router(on)
	if code, body := call(hOff, http.MethodPost, "/courses/"+cid+"/purchase", "", nil); code != http.StatusServiceUnavailable {
		t.Fatalf("покупка без провайдера: код %d, %s", code, body)
	}
	if code, body := call(hOff, http.MethodGet, "/payments/status", "", nil); code != http.StatusOK || !bytes.Contains(body, []byte(`"enabled":false`)) {
		t.Fatalf("статус без провайдера: %d %s", code, body)
	}
	if enrollMode(course, false, false) != enrollPaid || enrollMode(course, false, true) != enrollBuy {
		t.Fatal("режим записи платного курса: без провайдера paid, с провайдером buy")
	}

	// --- С провайдером: бесплатный курс купить нельзя, платный — можно.
	if code, _ := call(hOn, http.MethodPost, "/courses/"+strconv.FormatInt(free.ID(), 10)+"/purchase", "", nil); code != http.StatusBadRequest {
		t.Fatalf("покупка бесплатного: код %d", code)
	}
	type orderResp struct {
		ID          int64  `json:"id"`
		Status      string `json:"status"`
		AmountRub   int    `json:"amount_rub"`
		CheckoutURL string `json:"checkout_url"`
	}
	buy := func() orderResp {
		t.Helper()
		code, body := call(hOn, http.MethodPost, "/courses/"+cid+"/purchase", "", nil)
		var o orderResp
		if code != http.StatusOK || json.Unmarshal(body, &o) != nil {
			t.Fatalf("покупка: код %d, %s", code, body)
		}
		return o
	}
	first := buy()
	if first.Status != "pending" || first.AmountRub != 4900 || !strings.HasPrefix(first.CheckoutURL, "http://web.test/pay/dev?order="+strconv.FormatInt(first.ID, 10)) {
		t.Fatalf("заказ: %+v", first)
	}
	if again := buy(); again.ID != first.ID {
		t.Fatalf("повторная покупка должна вернуть тот же заказ: %d и %d", again.ID, first.ID)
	}

	// --- Webhook: подпись.
	sign := func(body string) string {
		m := hmac.New(sha256.New, []byte("whsec"))
		m.Write([]byte(body))
		return hex.EncodeToString(m.Sum(nil))
	}
	hook := func(body, signature string) int {
		t.Helper()
		code, _ := call(hOn, http.MethodPost, "/payments/webhook", body, map[string]string{"X-Signature": signature, "Content-Type": "application/json"})
		return code
	}
	oid := strconv.FormatInt(first.ID, 10)
	paid := `{"order_id":` + oid + `,"status":"paid","amount_rub":4900}`
	if code := hook(paid, "deadbeef"); code != http.StatusBadRequest {
		t.Fatalf("webhook с чужой подписью: код %d, ожидали 400", code)
	}
	enrolled := func() bool {
		ok, err := on.Enrollment.Query.Enrolled(ctx, student, course.ID())
		if err != nil {
			t.Fatal(err)
		}
		return ok
	}
	if enrolled() {
		t.Fatal("до оплаты студент не должен быть записан")
	}

	// Несовпавшая сумма: доступ не выдан, заказ закрыт как неудачный.
	wrong := `{"order_id":` + oid + `,"status":"paid","amount_rub":1}`
	if code := hook(wrong, sign(wrong)); code != http.StatusOK || enrolled() {
		t.Fatalf("несовпавшая сумма: код %d, записан %v", code, enrolled())
	}
	var status string
	if err := pool.QueryRow(ctx, `SELECT status FROM core.orders WHERE id = $1`, first.ID).Scan(&status); err != nil || status != "failed" {
		t.Fatalf("статус после несовпадения суммы: %q, %v", status, err)
	}

	// Новая покупка (прежний заказ закрыт) и верная оплата.
	second := buy()
	if second.ID == first.ID {
		t.Fatal("после закрытия заказа нужна новая оплата")
	}
	oid2 := strconv.FormatInt(second.ID, 10)
	good := `{"order_id":` + oid2 + `,"status":"paid","amount_rub":4900}`
	for i := 0; i < 3; i++ { // повторы webhook — не ошибка и ничего не дублируют
		if code := hook(good, sign(good)); code != http.StatusOK {
			t.Fatalf("webhook оплаты (повтор %d): код %d", i, code)
		}
	}
	if !enrolled() {
		t.Fatal("после оплаты студент должен быть записан")
	}
	var enrollments, paidOrders int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM core.enrollments WHERE user_id = $1 AND course_id = $2`, student, course.ID()).Scan(&enrollments)
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM core.orders WHERE user_id = $1 AND course_id = $2 AND status = 'paid'`, student, course.ID()).Scan(&paidOrders)
	if enrollments != 1 || paidOrders != 1 {
		t.Fatalf("записей %d, оплаченных заказов %d, ожидали по 1", enrollments, paidOrders)
	}
	// Статус заказа и повторная покупка после доступа.
	if code, body := call(hOn, http.MethodGet, "/courses/"+cid+"/order", "", nil); code != http.StatusOK || !bytes.Contains(body, []byte(`"status":"paid"`)) {
		t.Fatalf("статус заказа: %d %s", code, body)
	}
	if code, _ := call(hOn, http.MethodPost, "/courses/"+cid+"/purchase", "", nil); code != http.StatusConflict {
		t.Fatalf("покупка при уже имеющемся доступе: код %d, ожидали 409", code)
	}
	// Неизвестный заказ и мусор — 200 без последствий (не вечный повтор у провайдера).
	unknown := `{"order_id":999999999,"status":"paid","amount_rub":1}`
	if code := hook(unknown, sign(unknown)); code != http.StatusOK {
		t.Fatalf("webhook по неизвестному заказу: код %d", code)
	}
	if code := hook(`{"order_id":1,"status":"refunded"}`, sign(`{"order_id":1,"status":"refunded"}`)); code != http.StatusOK {
		t.Fatalf("webhook чужого типа: код %d", code)
	}

	// Курс с заказами не удаляется.
	if err := on.Courses.Command.Delete(ctx, course.ID()); err == nil {
		t.Fatal("курс с заказами не должен удаляться")
	} else if ae, ok := apperr.As(err); !ok || ae.Kind != apperr.KindConflict {
		t.Fatalf("ожидали конфликт, получили %v", err)
	}
}
