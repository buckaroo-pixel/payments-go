// Package consumer — подписка notifications на доменные события.
package consumer

import (
	"context"
	"encoding/json"
	"fmt"
	"log"

	"github.com/jackc/pgx/v5/pgxpool"

	notificationscommand "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/notifications/application/command"
	notificationsport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/notifications/application/port"
	notificationsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/notifications/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/broker"
)

// SubscribeAll — одна очередь на все источники уведомлений (не по очереди
// на событие: логика одна и та же — "превратить сухое событие в уведомление
// конкретному пользователю", плодить для этого несколько durable-очередей
// незачем). Событие остаётся "сухим" (только id) — текст на русском
// собирается здесь же, обогащая через узкие read-порты (courses/tasks/
// users), а не в самих доменах-источниках (события не должны знать о своих
// потребителях).
func SubscribeAll(ctx context.Context, br *broker.Broker, pool *pgxpool.Pool, cmd *notificationscommand.Service, coursesReader notificationsport.CourseReader, tasksReader notificationsport.TaskReader, usersReader notificationsport.UserReader, audience notificationsport.ReminderAudience) error {
	routingKeys := []string{
		StudentEnrolledEvent,
		GradedEvent,
		ChallengedEvent,
		AcceptedEvent,
		ReminderDueEvent,
		OrderPaidEvent,
	}
	return broker.Subscribe(ctx, br, pool, "core-api.notifications", routingKeys, "notifications", NewHandler(cmd, coursesReader, tasksReader, usersReader, audience))
}

// NewHandler — обработчик входящих событий: превращает событие в уведомления.
// Вынесен из SubscribeAll, чтобы его можно было прогнать без брокера (тесты).
func NewHandler(cmd *notificationscommand.Service, coursesReader notificationsport.CourseReader, tasksReader notificationsport.TaskReader, usersReader notificationsport.UserReader, audience notificationsport.ReminderAudience) func(ctx context.Context, e broker.Envelope) error {
	return func(ctx context.Context, e broker.Envelope) error {
		// Ключ — id события: отметка core.event_processed ставится после
		// обработчика, и повтор (сбой между ними) не должен дать второе
		// уведомление с тем же текстом.
		key := notificationsdomain.EventKey(e.ID.String())
		switch e.Name {
		case StudentEnrolledEvent:
			var ev StudentEnrolled
			if err := json.Unmarshal(e.Payload, &ev); err != nil {
				return err
			}
			course, err := coursesReader.Get(ctx, ev.CourseID)
			if err != nil {
				return err
			}
			if course == nil {
				log.Printf("core-api.notifications: курс %d из StudentEnrolled не найден, пропускаю", ev.CourseID)
				return nil
			}
			link := fmt.Sprintf("/courses/%d", ev.CourseID)
			_, err = cmd.Create(ctx, ev.UserID, "enrollment", "Вы записаны на курс", fmt.Sprintf("«%s»", course.Title), &link, key)
			return err

		case GradedEvent:
			var ev Graded
			if err := json.Unmarshal(e.Payload, &ev); err != nil {
				return err
			}
			// Пробный запуск и контрольный прогон — не зачёт: "Задача
			// зачтена" по ним была бы неправдой (см. submissions, Graded).
			// Исход автопроверки студент видит сразу на экране задачи —
			// колокольчик сообщает только оценку преподавателя.
			if ev.DryRun || !ev.Manual {
				return nil
			}
			task, err := tasksReader.Get(ctx, ev.TaskID)
			if err != nil {
				return err
			}
			if task == nil {
				log.Printf("core-api.notifications: задача %d из Graded не найдена, пропускаю", ev.TaskID)
				return nil
			}
			title := "Задача не зачтена"
			body := fmt.Sprintf("«%s»", task.Title)
			if ev.Passed {
				title = "Задача зачтена"
			} else if ev.Comment != nil && *ev.Comment != "" {
				body = fmt.Sprintf("«%s» — %s", task.Title, *ev.Comment)
			}
			link := taskLink(ev.CourseID, ev.TaskID)
			_, err = cmd.Create(ctx, ev.UserID, "grading", title, body, &link, key)
			return err

		case ChallengedEvent:
			var ev Challenged
			if err := json.Unmarshal(e.Payload, &ev); err != nil {
				return err
			}
			challenger, err := usersReader.GetByID(ctx, ev.ChallengerID)
			if err != nil {
				return err
			}
			task, err := tasksReader.Get(ctx, ev.TaskID)
			if err != nil {
				return err
			}
			if challenger == nil || task == nil {
				log.Printf("core-api.notifications: участник или задача из Challenged не найдены (challenger=%d, task=%d), пропускаю", ev.ChallengerID, ev.TaskID)
				return nil
			}
			link := fmt.Sprintf("/duels/%d", ev.DuelID)
			body := fmt.Sprintf("%s вызывает вас на дуэль по задаче «%s»", challenger.DisplayName, task.Title)
			_, err = cmd.Create(ctx, ev.OpponentID, "duel_challenge", "Вызов на дуэль", body, &link, key)
			return err

		case OrderPaidEvent:
			var ev OrderPaid
			if err := json.Unmarshal(e.Payload, &ev); err != nil {
				return err
			}
			if ev.UserID == 0 {
				return nil // покупатель удалил аккаунт — сообщать некому
			}
			course, err := coursesReader.Get(ctx, ev.CourseID)
			if err != nil {
				return err
			}
			if course == nil {
				log.Printf("core-api.notifications: курс %d из OrderPaid не найден, пропускаю", ev.CourseID)
				return nil
			}
			// Оплату подтверждает и письмо (если включено в настройках): это квитанция
			// покупателя — что оплачено, сколько и что доступ открыт.
			link := fmt.Sprintf("/courses/%d", ev.CourseID)
			body := fmt.Sprintf("Курс «%s» оплачен: заказ №%d на %s. Доступ открыт — можно начинать.", course.Title, ev.OrderID, formatRub(ev.AmountRub))
			_, err = cmd.Create(ctx, ev.UserID, "purchase", "Оплата получена", body, &link, key)
			return err

		case ReminderDueEvent:
			var ev ReminderDue
			if err := json.Unmarshal(e.Payload, &ev); err != nil {
				return err
			}
			// Получателей определяет groups на момент срабатывания: устаревшее
			// напоминание (расписание изменилось), скрытый урок и «все уже сдали» — nil.
			targets, err := audience.Audience(ctx, ev.GroupID, ev.LessonID, ev.Kind, ev.At)
			if err != nil {
				return err
			}
			if targets == nil {
				return nil
			}
			kind, title, body := reminderText(ev.Kind, targets)
			if kind == "" {
				log.Printf("core-api.notifications: неизвестный вид напоминания %q, пропускаю", ev.Kind)
				return nil
			}
			link := fmt.Sprintf("/courses/%d/lessons/%d", targets.CourseID, ev.LessonID)
			// Всем получателям — одной пачкой; ключ — id события (уникален по паре
			// «пользователь, ключ»), повторная доставка события дублей не даёт.
			_, err = cmd.CreateForUsers(ctx, targets.UserIDs, kind, title, body, &link, key)
			return err

		case AcceptedEvent:
			var ev Accepted
			if err := json.Unmarshal(e.Payload, &ev); err != nil {
				return err
			}
			opponent, err := usersReader.GetByID(ctx, ev.OpponentID)
			if err != nil {
				return err
			}
			task, err := tasksReader.Get(ctx, ev.TaskID)
			if err != nil {
				return err
			}
			if opponent == nil || task == nil {
				log.Printf("core-api.notifications: участник или задача из Accepted не найдены (opponent=%d, task=%d), пропускаю", ev.OpponentID, ev.TaskID)
				return nil
			}
			link := fmt.Sprintf("/duels/%d", ev.DuelID)
			body := fmt.Sprintf("%s принял вызов по задаче «%s». Старт через несколько секунд", opponent.DisplayName, task.Title)
			_, err = cmd.Create(ctx, ev.ChallengerID, "duel_accepted", "Вызов принят", body, &link, key)
			return err
		}
		return nil
	}
}

// reminderText — вид, заголовок и текст уведомления по напоминанию; пустой вид —
// напоминание неизвестного вида.
func reminderText(kind string, t *notificationsport.ReminderTargets) (nkind, title, body string) {
	switch kind {
	case "opened":
		return "lesson_opened", fmt.Sprintf("Открылся урок «%s»", t.LessonTitle),
			fmt.Sprintf("Поток «%s»: урок открыт по расписанию — можно начинать.", t.GroupName)
	case "soon":
		return "deadline_soon", fmt.Sprintf("Срок скоро: «%s»", t.LessonTitle),
			fmt.Sprintf("Поток «%s»: срок сдачи урока наступает меньше чем через сутки, а задачи ещё не сданы.", t.GroupName)
	}
	return "", "", ""
}

// taskLink — ссылка на задачу с учётом додзё-миссий (courseID == nil).
func taskLink(courseID *int64, taskID int64) string {
	if courseID == nil {
		return fmt.Sprintf("/missions/%d", taskID)
	}
	return fmt.Sprintf("/courses/%d/tasks/%d", *courseID, taskID)
}

// EmailRequestedEvent — «нужно отправить письмо» (notifications): канал почты.
const EmailRequestedEvent = "notifications.EmailRequested"

// DigestDueEvent — «пора отправить дайджест» (его публикует планировщик утром по поясу получателя).
const DigestDueEvent = "notifications.DigestDue"

// SubscribeEmails — канал почты: отдельный подписчик на notifications.EmailRequested
// (своя очередь, свои повторы и DLX), как и положено каналу доставки. Письма уходят
// через cmd.SendEmail: условия (настройки, подтверждённость адреса, SMTP) проверяются
// там на момент отправки. Настоящая ошибка SMTP возвращается — брокер повторит.
func SubscribeEmails(ctx context.Context, br *broker.Broker, pool *pgxpool.Pool, cmd *notificationscommand.Service) error {
	return broker.Subscribe(ctx, br, pool, "core-api.notification-emails", []string{EmailRequestedEvent, DigestDueEvent}, "notification-emails", NewEmailHandler(cmd))
}

// NewEmailHandler — обработчик EmailRequested; вынесен для проверки без брокера.
func NewEmailHandler(cmd *notificationscommand.Service) func(ctx context.Context, e broker.Envelope) error {
	return func(ctx context.Context, e broker.Envelope) error {
		if e.Name == DigestDueEvent {
			var ev notificationsdomain.DigestDue
			if err := json.Unmarshal(e.Payload, &ev); err != nil {
				return err
			}
			return cmd.SendDigest(ctx, ev.UserID)
		}
		var ev notificationsdomain.EmailRequested
		if err := json.Unmarshal(e.Payload, &ev); err != nil {
			return err
		}
		return cmd.SendEmail(ctx, ev)
	}
}

// formatRub — «1 500 ₽» (неразрывные пробелы между разрядами не нужны: текст идёт и в письмо).
func formatRub(v int) string {
	s := fmt.Sprint(v)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + " " + s[i:]
	}
	return s + " ₽"
}
