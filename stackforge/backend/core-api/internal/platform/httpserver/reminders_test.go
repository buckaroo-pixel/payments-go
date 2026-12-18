package httpserver

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"

	coursesdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/courses/domain"
	groupsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/groups/domain"
	lessonsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/lessons/domain"
	notificationsconsumer "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/notifications/adapters/in/consumer"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/broker"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/composition/bridge"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db/dbtest"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/scheduler"
)

// Напоминания по расписанию потока через планировщик отложенных событий: расписание
// ставит у каждого напоминания своё время; воркер в это время публикует событие, а
// подписчик создаёт уведомления пачкой. «Открылся» — всем участникам, «срок скоро» —
// только не сдавшим все задачи; о далёком сроке заранее, о давно открывшемся уроке, о
// теории и о скрытом уроке не напоминаем; повторы никого не уведомляют второй раз,
// перенос срока отменяет прежнее напоминание и ставит новое, устаревшее событие
// (расписание уже другое) ничего не создаёт.
func TestScheduleRemindersViaScheduler(t *testing.T) {
	svc, pool := opsServices(t)
	s := opsSeed{t: t, pool: pool, ctx: context.Background()}
	ctx := context.Background()

	course, err := svc.Courses.Command.Create(ctx, dbtest.Unique("rem"), "Курс вуза", "", nil, "code_judge", coursesdomain.Offer{})
	if err != nil {
		t.Fatal(err)
	}
	s.cleanup("courses", course.ID())
	if _, err := svc.Courses.Command.Publish(ctx, course.ID()); err != nil {
		t.Fatal(err)
	}
	mk := func(slug string) int64 {
		l, err := svc.Lessons.Command.Create(ctx, course.ID(), lessonsdomain.Draft{Slug: slug, Title: "Урок " + slug})
		if err != nil {
			t.Fatal(err)
		}
		return l.ID()
	}
	soonL, farL, openedL, oldOpenL, theoryL, hiddenL := mk("soon"), mk("far"), mk("opened"), mk("oldopen"), mk("theory"), mk("hidden")
	task := func(slug string, lesson int64) int64 {
		id := s.id(`INSERT INTO core.tasks (type, slug, title, description, difficulty, language_id, kyu_tier, verified_at, course_id, lesson_id)
			VALUES ('code_judge', $1, $2, 'условие', 'easy', 71, 10, now(), $3, $4) RETURNING id`, slug, "Задача "+slug, course.ID(), lesson)
		s.cleanup("tasks", id)
		return id
	}
	soonTask := task("t-soon", soonL)
	task("t-far", farL)
	task("t-hidden", hiddenL)

	owner, done, pending := s.user(nil), s.user(nil), s.user(nil)
	g, err := svc.Groups.Command.Create(ctx, "ИВТ-21", "Вуз", "осень 2026", course.ID(), owner)
	if err != nil {
		t.Fatal(err)
	}
	s.cleanup("groups", g.ID())
	for _, u := range []int64{done, pending} {
		if err := svc.Groups.Command.AddMember(ctx, owner, false, g.ID(), u); err != nil {
			t.Fatal(err)
		}
	}
	s.submission(soonTask, done, "passed", false, time.Now())
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM core.scheduled_events WHERE scope = $1`, "groups:"+itoa(g.ID()))
		_, _ = pool.Exec(context.Background(), `DELETE FROM core.event_outbox WHERE name = 'groups.ReminderDue' AND payload->>'group_id' = $1`, itoa(g.ID()))
		_, _ = pool.Exec(context.Background(), `DELETE FROM core.notifications WHERE user_id = ANY($1)`, []int64{done, pending})
	})

	now := time.Now().UTC().Truncate(time.Second)
	at := func(d time.Duration) *time.Time { v := now.Add(d); return &v }
	err = svc.Groups.Command.SetSchedule(ctx, owner, false, g.ID(), []groupsdomain.ScheduleEntry{
		{LessonID: soonL, DueAt: at(10 * time.Hour)},            // срок через 10 ч → «срок скоро» сразу
		{LessonID: farL, DueAt: at(5 * 24 * time.Hour)},         // срок далеко → сработает за сутки до срока
		{LessonID: openedL, OpensAt: at(-2 * time.Hour)},        // открылся 2 ч назад → «открылся» сразу
		{LessonID: oldOpenL, OpensAt: at(-10 * 24 * time.Hour)}, // открылся давно → не объявляется
		{LessonID: theoryL, DueAt: at(5 * time.Hour)},           // теория: сдавать нечего
		{LessonID: hiddenL, DueAt: at(3 * time.Hour)},           // потом скроем: напоминать не о чем
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Lessons.Command.Unpublish(ctx, hiddenL); err != nil {
		t.Fatal(err)
	}

	// У каждого напоминания своё назначенное время.
	fireAt := func(lesson int64, kind string) *time.Time {
		var t *time.Time
		err := pool.QueryRow(ctx, `SELECT fire_at FROM core.scheduled_events WHERE scope = $1 AND payload->>'lesson_id' = $2 AND payload->>'kind' = $3 AND fired_at IS NULL`,
			"groups:"+itoa(g.ID()), itoa(lesson), kind).Scan(&t)
		if err != nil {
			return nil
		}
		return t
	}
	if f := fireAt(farL, "soon"); f == nil || f.Sub(*at(4 * 24 * time.Hour)).Abs() > 2*time.Second {
		t.Fatalf("далёкий срок должен сработать за сутки до срока (через 4 суток): %v", f)
	}
	if f := fireAt(soonL, "soon"); f == nil || time.Since(*f) > 5*time.Second {
		t.Fatalf("срок через 10 часов — напоминание сразу: %v", f)
	}
	if fireAt(oldOpenL, "opened") != nil {
		t.Fatal("давно открытый урок не объявляется")
	}

	d := scheduler.NewDispatcher(pool, scheduler.Config{}, nil)
	handler := notificationsconsumer.NewHandler(svc.Notifications.Command, nil, nil, nil, bridge.NewNotificationsReminders(svc.Groups.Query))
	events := func() []broker.Envelope {
		rows, err := pool.Query(ctx, `SELECT id, name, occurred_at, payload FROM core.event_outbox WHERE name = 'groups.ReminderDue' AND payload->>'group_id' = $1 ORDER BY occurred_at, id`, itoa(g.ID()))
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var out []broker.Envelope
		for rows.Next() {
			var e broker.Envelope
			if err := rows.Scan(&e.ID, &e.Name, &e.OccurredAt, &e.Payload); err != nil {
				t.Fatal(err)
			}
			out = append(out, e)
		}
		return out
	}
	deliverAll := func() {
		for _, e := range events() {
			if err := handler(ctx, e); err != nil {
				t.Fatal(err)
			}
		}
	}
	count := func(user int64, kind string, lesson int64) int {
		var n int
		link := "/courses/" + itoa(course.ID()) + "/lessons/" + itoa(lesson)
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM core.notifications WHERE user_id = $1 AND kind = $2 AND link = $3`, user, kind, link).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	// Воркер публикует созревшее одной пачкой: soon, opened, теория и скрытый урок — 4
	// события; будущее (farL) не трогает.
	fired, err := d.FireDue(ctx, time.Now())
	if err != nil || fired != 4 || len(events()) != 4 {
		t.Fatalf("опубликовано %d (%v), в outbox %d, ожидали 4", fired, err, len(events()))
	}
	if count(pending, "deadline_soon", soonL) != 0 {
		t.Fatal("до доставки события уведомлений быть не должно")
	}
	deliverAll()
	if count(pending, "deadline_soon", soonL) != 1 || count(done, "deadline_soon", soonL) != 0 {
		t.Fatalf("«срок скоро»: не сдавший %d, сдавший %d, ожидали 1 и 0", count(pending, "deadline_soon", soonL), count(done, "deadline_soon", soonL))
	}
	if count(pending, "lesson_opened", openedL) != 1 || count(done, "lesson_opened", openedL) != 1 {
		t.Fatal("«урок открылся» должен прийти всем участникам")
	}
	for name, lesson := range map[string]int64{"теория": theoryL, "скрытый урок": hiddenL, "далёкий срок": farL, "давно открытый": oldOpenL} {
		if count(pending, "deadline_soon", lesson)+count(pending, "lesson_opened", lesson) != 0 {
			t.Fatalf("%s: напоминать не должны", name)
		}
	}

	// Повторы: воркер ничего нового не публикует, повторная доставка не дублирует.
	if n, err := d.FireDue(ctx, time.Now()); err != nil || n != 0 {
		t.Fatalf("повторный проход воркера: %d, %v", n, err)
	}
	deliverAll()
	if count(pending, "deadline_soon", soonL) != 1 || count(pending, "lesson_opened", openedL) != 1 {
		t.Fatal("повторная доставка не должна дублировать уведомления")
	}

	// Перенос срока: прежние несработавшие напоминания отменены, на новый срок — новое.
	err = svc.Groups.Command.SetSchedule(ctx, owner, false, g.ID(), []groupsdomain.ScheduleEntry{{LessonID: soonL, DueAt: at(12 * time.Hour)}})
	if err != nil {
		t.Fatal(err)
	}
	if fireAt(farL, "soon") != nil {
		t.Fatal("напоминание снятого с расписания урока должно быть отменено")
	}
	if n, err := d.FireDue(ctx, time.Now()); err != nil || n != 1 {
		t.Fatalf("после переноса срока: опубликовано %d, %v", n, err)
	}
	deliverAll()
	if count(pending, "deadline_soon", soonL) != 2 {
		t.Fatalf("после переноса срока ожидали новое напоминание, всего %d", count(pending, "deadline_soon", soonL))
	}

	// Устаревшее событие: оно относится к прежнему сроку, расписание уже другое.
	stale, _ := json.Marshal(groupsdomain.ReminderDue{GroupID: g.ID(), LessonID: soonL, Kind: groupsdomain.ReminderDueSoon, At: *at(10 * time.Hour)})
	if err := handler(ctx, broker.Envelope{ID: uuid.New(), Name: "groups.ReminderDue", Payload: stale}); err != nil {
		t.Fatal(err)
	}
	if count(pending, "deadline_soon", soonL) != 2 {
		t.Fatal("устаревшее напоминание не должно создавать уведомлений")
	}
}

func itoa(n int64) string {
	if n == 0 {
		return "0"
	}
	digits := []byte{}
	for n > 0 {
		digits = append([]byte{byte('0' + n%10)}, digits...)
		n /= 10
	}
	return string(digits)
}
