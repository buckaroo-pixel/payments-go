package httpserver

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	notificationsconsumer "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/notifications/adapters/in/consumer"
	ordersdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/orders/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/broker"

	notificationspostgres "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/notifications/adapters/out/postgres"
	notificationscommand "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/notifications/application/command"
	notificationsport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/notifications/application/port"
	notificationsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/notifications/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/mailer"
)

type fakeMailer struct {
	sent []string
	err  error
}

func (f *fakeMailer) Send(_ context.Context, to, _ string, _ mailer.Message) error {
	if f.err != nil {
		return f.err
	}
	f.sent = append(f.sent, to)
	return nil
}

type fakeUsers struct {
	byID map[int64]*notificationsport.User
}

func (f fakeUsers) GetByID(_ context.Context, id int64) (*notificationsport.User, error) {
	return f.byID[id], nil
}

// Настройки уведомлений: значения по умолчанию, сохранение, каналы по категории; почтовый
// канал — письмо только при включённой почте, подтверждённом адресе и настроенном SMTP,
// повторная доставка письма не дублирует, ненастроенный SMTP — «пропущено», не ошибка.
func TestNotificationSettingsAndEmail(t *testing.T) {
	svc, pool := opsServices(t)
	s := opsSeed{t: t, pool: pool, ctx: context.Background()}
	ctx := context.Background()
	verified, unverified, optedOut := s.user(nil), s.user(nil), s.user(nil)
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM core.event_outbox WHERE name = 'notifications.EmailRequested' AND payload->>'user_id' = ANY($1)`, []string{itoa(verified), itoa(unverified), itoa(optedOut)})
	})

	// По умолчанию: колокольчик везде, почта — у расписания, проверки и сообщений преподавателя.
	items, err := svc.Notifications.Query.Settings(ctx, verified)
	if err != nil || len(items) != len(notificationsdomain.Categories()) {
		t.Fatalf("настройки: %d, %v", len(items), err)
	}
	for _, it := range items {
		wantMail := it.Category == notificationsdomain.CategorySchedule || it.Category == notificationsdomain.CategoryGrading || it.Category == notificationsdomain.CategoryTeacher || it.Category == notificationsdomain.CategoryPurchases
		if !it.Channels.InApp || it.Channels.Email != wantMail {
			t.Fatalf("по умолчанию %s: %+v", it.Category, it.Channels)
		}
	}
	if _, err := notificationsdomain.ParseCategory("nope"); err == nil {
		t.Fatal("неизвестная категория должна отвергаться")
	}

	// Сохранение: у optedOut расписание — без письма и без колокольчика.
	if err := svc.Notifications.Command.SaveSettings(ctx, optedOut, map[notificationsdomain.Category]notificationsdomain.Channels{
		notificationsdomain.CategorySchedule: {InApp: false, Email: false},
	}); err != nil {
		t.Fatal(err)
	}
	items, _ = svc.Notifications.Query.Settings(ctx, optedOut)
	if items[0].Category != notificationsdomain.CategorySchedule || items[0].Channels.InApp || items[0].Channels.Email {
		t.Fatalf("настройка не сохранилась: %+v", items[0])
	}

	// Доставка пачкой по настройкам: колокольчик — verified и unverified, optedOut — нет.
	key := "test:reminder:" + itoa(verified)
	n, err := svc.Notifications.Command.CreateForUsers(ctx, []int64{verified, unverified, optedOut}, "deadline_soon", "Срок скоро", "Сдайте задачу", nil, key)
	if err != nil || n != 2 {
		t.Fatalf("колокольчик: создано %d, %v, ожидали 2", n, err)
	}
	deliveries := func() map[int64]string {
		rows, err := pool.Query(ctx, `SELECT user_id, status FROM core.email_deliveries WHERE dedup_key = $1`, key)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		out := map[int64]string{}
		for rows.Next() {
			var id int64
			var st string
			_ = rows.Scan(&id, &st)
			out[id] = st
		}
		return out
	}
	if d := deliveries(); len(d) != 2 || d[verified] != "pending" || d[unverified] != "pending" || d[optedOut] != "" {
		t.Fatalf("журнал писем: %v", d)
	}
	// Повтор доставки события: ни второй строки колокольчика, ни второго письма.
	if n, err := svc.Notifications.Command.CreateForUsers(ctx, []int64{verified, unverified, optedOut}, "deadline_soon", "Срок скоро", "Сдайте задачу", nil, key); err != nil || n != 0 {
		t.Fatalf("повтор: создано %d, %v", n, err)
	}
	var queued int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM core.event_outbox WHERE name = 'notifications.EmailRequested' AND payload->>'dedup_key' = $1`, key).Scan(&queued)
	if queued != 2 {
		t.Fatalf("в outbox писем %d, ожидали 2", queued)
	}

	// Отправка: свой сервис с подставным SMTP.
	fm := &fakeMailer{}
	users := fakeUsers{byID: map[int64]*notificationsport.User{
		verified:   {Email: "ok@example.com", EmailVerified: true},
		unverified: {Email: "typo@example.com", EmailVerified: false},
	}}
	cmd := notificationscommand.NewService(notificationspostgres.NewRepository(pool), db.NewTransactor(pool), nil, nil, fm, users, nil, "https://sf.example")
	ev := func(u int64) notificationsdomain.EmailRequested {
		link := "/courses/1/lessons/2"
		return notificationsdomain.EmailRequested{UserID: u, Kind: "deadline_soon", Title: "Срок скоро", Body: "Сдайте задачу", Link: &link, DedupKey: key}
	}
	if err := cmd.SendEmail(ctx, ev(verified)); err != nil {
		t.Fatal(err)
	}
	if err := cmd.SendEmail(ctx, ev(unverified)); err != nil {
		t.Fatal(err)
	}
	if len(fm.sent) != 1 || fm.sent[0] != "ok@example.com" {
		t.Fatalf("отправлено: %v, ожидали только подтверждённый адрес", fm.sent)
	}
	if d := deliveries(); d[verified] != "sent" || d[unverified] != "skipped" {
		t.Fatalf("статусы: %v", d)
	}
	// Пользователь выключил почту уже после постановки — письмо не уходит.
	_ = cmd.SaveSettings(ctx, verified, map[notificationsdomain.Category]notificationsdomain.Channels{notificationsdomain.CategorySchedule: {InApp: true, Email: false}})
	if err := cmd.SendEmail(ctx, ev(verified)); err != nil || len(fm.sent) != 1 {
		t.Fatalf("после отключения: %v, %v", fm.sent, err)
	}
	// SMTP не настроен — пропуск без ошибки; настоящий сбой — ошибка (брокер повторит).
	_ = cmd.SaveSettings(ctx, verified, map[notificationsdomain.Category]notificationsdomain.Channels{notificationsdomain.CategorySchedule: {InApp: true, Email: true}})
	fm.err = mailer.ErrNotConfigured
	if err := cmd.SendEmail(ctx, ev(verified)); err != nil {
		t.Fatalf("ненастроенный SMTP не ошибка: %v", err)
	}
	if d := deliveries(); d[verified] != "skipped" {
		t.Fatalf("статус при ненастроенном SMTP: %v", d)
	}
	fm.err = errors.New("smtp: connection refused")
	if err := cmd.SendEmail(ctx, ev(verified)); err == nil {
		t.Fatal("сбой отправки должен возвращаться для повтора")
	}
}

type fakeCourses struct{}

func (fakeCourses) Get(_ context.Context, _ int64) (*notificationsport.Course, error) {
	return &notificationsport.Course{Title: "Python с нуля"}, nil
}

// Оплата курса: событие orders.OrderPaid даёт покупателю уведомление-квитанцию и письмо
// (по умолчанию включено), повторная доставка события ничего не дублирует.
func TestOrderPaidNotifiesBuyer(t *testing.T) {
	svc, pool := opsServices(t)
	s := opsSeed{t: t, pool: pool, ctx: context.Background()}
	ctx := context.Background()
	buyer := s.user(nil)
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM core.event_outbox WHERE name = 'notifications.EmailRequested' AND payload->>'user_id' = $1`, itoa(buyer))
	})

	handler := notificationsconsumer.NewHandler(svc.Notifications.Command, fakeCourses{}, nil, nil, nil)
	payload, _ := json.Marshal(ordersdomain.OrderPaid{OrderID: 77, UserID: buyer, CourseID: 5, AmountRub: 12500})
	ev := broker.Envelope{ID: uuid.New(), Name: ordersdomain.OrderPaid{}.Name(), Payload: payload}
	for i := 0; i < 2; i++ { // второй раз — повторная доставка
		if err := handler(ctx, ev); err != nil {
			t.Fatal(err)
		}
	}
	var n int
	var body string
	if err := pool.QueryRow(ctx, `SELECT count(*), COALESCE(max(body), '') FROM core.notifications WHERE user_id = $1 AND kind = 'purchase'`, buyer).Scan(&n, &body); err != nil {
		t.Fatal(err)
	}
	if n != 1 || !strings.Contains(body, "Python с нуля") || !strings.Contains(body, "12 500 ₽") || !strings.Contains(body, "№77") {
		t.Fatalf("уведомление об оплате: %d, %q", n, body)
	}
	var mails int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM core.event_outbox WHERE name = 'notifications.EmailRequested' AND payload->>'user_id' = $1`, itoa(buyer)).Scan(&mails)
	if mails != 1 {
		t.Fatalf("писем в очереди %d, ожидали 1", mails)
	}
	// Покупатель удалил аккаунт — сообщать некому, не ошибка.
	gone, _ := json.Marshal(ordersdomain.OrderPaid{OrderID: 78, UserID: 0, CourseID: 5, AmountRub: 100})
	if err := handler(ctx, broker.Envelope{ID: uuid.New(), Name: ordersdomain.OrderPaid{}.Name(), Payload: gone}); err != nil {
		t.Fatal(err)
	}
}

// Дайджест: в режиме «раз в день» письма копятся и уходят одним письмом утром по поясу
// получателя; квитанции об оплате — сразу; пустая очередь, неподтверждённая почта и
// ненастроенный SMTP писем не шлют.
func TestEmailDigest(t *testing.T) {
	svc, pool := opsServices(t)
	s := opsSeed{t: t, pool: pool, ctx: context.Background()}
	ctx := context.Background()
	daily, instant, unverified := s.user(nil), s.user(nil), s.user(nil)
	ids := []string{itoa(daily), itoa(instant), itoa(unverified)}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM core.scheduled_events WHERE scope = ANY($1)`, []string{"notifications:digest:" + ids[0], "notifications:digest:" + ids[2]})
		_, _ = pool.Exec(context.Background(), `DELETE FROM core.event_outbox WHERE name IN ('notifications.EmailRequested','notifications.DigestDue') AND (payload->>'user_id') = ANY($1)`, ids)
	})
	for _, u := range []int64{daily, unverified} {
		tz := "Asia/Almaty"
		mode := "daily"
		if err := svc.Notifications.Command.SaveEmailSettings(ctx, u, &mode, &tz); err != nil {
			t.Fatal(err)
		}
	}
	if err := svc.Notifications.Command.SaveEmailSettings(ctx, daily, strPtr("weekly"), nil); err == nil {
		t.Fatal("неизвестный режим должен отвергаться")
	}
	if err := svc.Notifications.Command.SaveEmailSettings(ctx, daily, nil, strPtr("Mars/Base")); err == nil {
		t.Fatal("неизвестный пояс должен отвергаться")
	}
	if st, _ := svc.Notifications.Query.EmailSettings(ctx, daily); st.Mode != notificationsdomain.ModeDaily || st.Timezone != "Asia/Almaty" {
		t.Fatalf("режим не сохранился: %+v", st)
	}
	if st, _ := svc.Notifications.Query.EmailSettings(ctx, instant); st.Mode != notificationsdomain.ModeInstant {
		t.Fatalf("по умолчанию «сразу»: %+v", st)
	}

	all := []int64{daily, instant, unverified}
	for _, k := range []string{"a", "b"} {
		if _, err := svc.Notifications.Command.CreateForUsers(ctx, all, "deadline_soon", "Срок "+k, "Сдайте "+k, nil, "digest:"+k+":"+ids[0]); err != nil {
			t.Fatal(err)
		}
	}
	// Повторная доставка того же уведомления пункт не дублирует.
	_, _ = svc.Notifications.Command.CreateForUsers(ctx, all, "deadline_soon", "Срок a", "Сдайте a", nil, "digest:a:"+ids[0])
	count := func(q string, args ...any) int {
		var n int
		if err := pool.QueryRow(ctx, q, args...).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if n := count(`SELECT count(*) FROM core.email_digest_items WHERE user_id = $1 AND status = 'pending'`, daily); n != 2 {
		t.Fatalf("пунктов в очереди %d, ожидали 2", n)
	}
	if n := count(`SELECT count(*) FROM core.email_digest_items WHERE user_id = $1`, instant); n != 0 {
		t.Fatal("режим «сразу» в очередь не попадает")
	}
	if n := count(`SELECT count(*) FROM core.event_outbox WHERE name = 'notifications.EmailRequested' AND payload->>'user_id' = $1`, itoa(instant)); n != 2 {
		t.Fatalf("писем «сразу» %d, ожидали 2", n)
	}
	if n := count(`SELECT count(*) FROM core.event_outbox WHERE name = 'notifications.EmailRequested' AND payload->>'user_id' = $1`, itoa(daily)); n != 0 {
		t.Fatal("в режиме дайджеста одиночных писем нет")
	}
	// Одно событие на утро, и оно в 08:00 по Алма-Ате.
	var fire time.Time
	if n := count(`SELECT count(*) FROM core.scheduled_events WHERE scope = $1 AND fired_at IS NULL`, "notifications:digest:"+ids[0]); n != 1 {
		t.Fatalf("событий дайджеста %d, ожидали 1", n)
	}
	_ = pool.QueryRow(ctx, `SELECT fire_at FROM core.scheduled_events WHERE scope = $1`, "notifications:digest:"+ids[0]).Scan(&fire)
	if loc, _ := time.LoadLocation("Asia/Almaty"); fire.In(loc).Hour() != 8 || fire.In(loc).Minute() != 0 || !fire.After(time.Now()) {
		t.Fatalf("время дайджеста: %v", fire)
	}
	// Квитанция об оплате уходит сразу даже в режиме дайджеста.
	if _, err := svc.Notifications.Command.Create(ctx, daily, "purchase", "Оплата получена", "Курс оплачен", nil, "purchase:"+ids[0]); err != nil {
		t.Fatal(err)
	}
	if n := count(`SELECT count(*) FROM core.event_outbox WHERE name = 'notifications.EmailRequested' AND payload->>'user_id' = $1`, itoa(daily)); n != 1 {
		t.Fatalf("квитанция должна уйти сразу: %d", n)
	}

	// Отправка дайджеста.
	fm := &fakeMailer{}
	users := fakeUsers{byID: map[int64]*notificationsport.User{
		daily:      {Email: "d@example.com", EmailVerified: true},
		unverified: {Email: "u@example.com", EmailVerified: false},
	}}
	cmd := notificationscommand.NewService(notificationspostgres.NewRepository(pool), db.NewTransactor(pool), nil, nil, fm, users, nil, "https://sf.example")
	if err := cmd.SendDigest(ctx, daily); err != nil || len(fm.sent) != 1 || fm.sent[0] != "d@example.com" {
		t.Fatalf("дайджест: %v %v", fm.sent, err)
	}
	if n := count(`SELECT count(*) FROM core.email_digest_items WHERE user_id = $1 AND status = 'sent'`, daily); n != 2 {
		t.Fatalf("отправленных пунктов %d", n)
	}
	if err := cmd.SendDigest(ctx, daily); err != nil || len(fm.sent) != 1 {
		t.Fatalf("пустая очередь не должна давать письмо: %v %v", fm.sent, err)
	}
	if err := cmd.SendDigest(ctx, unverified); err != nil || len(fm.sent) != 1 {
		t.Fatalf("неподтверждённая почта: %v %v", fm.sent, err)
	}
	if n := count(`SELECT count(*) FROM core.email_digest_items WHERE user_id = $1 AND status = 'skipped'`, unverified); n != 2 {
		t.Fatalf("пропущенных пунктов %d", n)
	}
	// Сбой SMTP — пункты остаются в очереди для повтора; ненастроенный SMTP — пропуск.
	_, _ = svc.Notifications.Command.CreateForUsers(ctx, []int64{daily}, "deadline_soon", "Срок c", "Сдайте c", nil, "digest:c:"+ids[0])
	fm.err = errors.New("smtp: connection refused")
	if err := cmd.SendDigest(ctx, daily); err == nil {
		t.Fatal("сбой SMTP должен возвращаться для повтора")
	}
	if n := count(`SELECT count(*) FROM core.email_digest_items WHERE user_id = $1 AND status = 'pending'`, daily); n != 1 {
		t.Fatalf("после сбоя пункт должен остаться: %d", n)
	}
	fm.err = mailer.ErrNotConfigured
	if err := cmd.SendDigest(ctx, daily); err != nil {
		t.Fatalf("ненастроенный SMTP не ошибка: %v", err)
	}
	if n := count(`SELECT count(*) FROM core.email_digest_items WHERE user_id = $1 AND status = 'pending'`, daily); n != 0 {
		t.Fatalf("после пропуска очередь должна быть пуста: %d", n)
	}
}

func strPtr(s string) *string { return &s }
