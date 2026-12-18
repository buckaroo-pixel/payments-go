// Package command — операции notifications, которые мутируют состояние:
// Create/MarkRead/MarkAllRead.
package command

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"

	notificationsport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/notifications/application/port"
	notificationsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/notifications/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/mailer"
)

type Service struct {
	repo      notificationsport.Repository
	tx        db.Transactor
	signals   notificationsport.Signaler
	publisher notificationsport.EventPublisher
	mailer    notificationsport.Mailer
	digests   notificationsport.DigestScheduler
	users     notificationsport.UserReader
	webURL    string
}

// NewService собирает сервис. mailer, users и webURL нужны только отправке писем
// (SendEmail): адрес и подтверждённость почты берутся на момент отправки, ссылки в
// письме — абсолютные от webURL.
func NewService(repo notificationsport.Repository, tx db.Transactor, signals notificationsport.Signaler, publisher notificationsport.EventPublisher,
	mailer notificationsport.Mailer, users notificationsport.UserReader, digests notificationsport.DigestScheduler, webURL string) *Service {
	return &Service{repo: repo, tx: tx, signals: signals, publisher: publisher, mailer: mailer, users: users, digests: digests, webURL: strings.TrimRight(webURL, "/")}
}

// signal — после коммита, без влияния на результат: уведомление уже
// сохранено, а потерянный сигнал догонит запасной поллинг колокольчика.
func (s *Service) signal(ctx context.Context, userID int64) {
	if err := s.signals.Signal(ctx, userID); err != nil {
		slog.Warn("notifications: сигнал не отправлен", "user_id", userID, "err", err)
	}
}

// Create — вызывается из подписчиков доменных событий (см. adapters/in/consumer) и из
// groups (заметка преподавателя). dedupKey — см. notificationsdomain.NewNotification:
// подписчики передают id события, повторная доставка не даёт ни второй строки в
// колокольчике, ни второго письма. Каналы доставки определяют настройки получателя
// (см. deliver). Возвращает уведомление; если колокольчик у получателя выключен или
// строка уже была, id у него не заполнен.
func (s *Service) Create(ctx context.Context, userID int64, kind, title, body string, link *string, dedupKey string) (*notificationsdomain.Notification, error) {
	n := notificationsdomain.NewNotification(userID, kind, title, body, link, dedupKey)
	if _, err := s.deliver(ctx, []int64{userID}, kind, title, body, link, dedupKey); err != nil {
		return nil, err
	}
	return n, nil
}

// deliver создаёт уведомление пачке пользователей по их настройкам: колокольчик — тем, у
// кого он включён для категории вида; письмо — тем, у кого включена почта (событие
// notifications.EmailRequested, само письмо отправляет подписчик). Всё в одной
// транзакции; после коммита каждому, кому создана строка колокольчика, уходит сигнал.
// Идемпотентна по ключу: колокольчик — ON CONFLICT, почта — журнал email_deliveries.
// Возвращает число созданных строк колокольчика.
func (s *Service) deliver(ctx context.Context, userIDs []int64, kind, title, body string, link *string, dedupKey string) (int, error) {
	if len(userIDs) == 0 {
		return 0, nil
	}
	category, known := notificationsdomain.CategoryOf(kind)
	var prefs map[int64]notificationsdomain.Channels
	if known {
		var err error
		if prefs, err = s.repo.PreferencesFor(ctx, userIDs, category); err != nil {
			return 0, err
		}
	}
	inApp := make([]int64, 0, len(userIDs))
	var mail []int64
	for _, id := range userIDs {
		ch := notificationsdomain.Channels{InApp: true}
		if known {
			ch = notificationsdomain.DefaultChannels(category)
			if p, ok := prefs[id]; ok {
				ch = p
			}
		}
		if ch.InApp {
			inApp = append(inApp, id)
		}
		if ch.Email {
			mail = append(mail, id)
		}
	}

	// Без ключа письмо нельзя дедуплицировать — берём уникальный (письмо уйдёт один раз
	// на вызов, как и раньше колокольчик без ключа).
	mailKey := dedupKey
	if mailKey == "" {
		mailKey = uuid.NewString()
	}
	// Режим почты: «раз в день» — в очередь дайджеста, «сразу» (и квитанции при любом
	// режиме) — отдельным письмом.
	var daily []int64
	if len(mail) > 0 && s.digests != nil && !notificationsdomain.Transactional(kind) {
		modes, err := s.repo.EmailSettingsFor(ctx, mail)
		if err != nil {
			return 0, err
		}
		instant := mail[:0:0]
		for _, id := range mail {
			if modes[id].Mode == notificationsdomain.ModeDaily {
				daily = append(daily, id)
			} else {
				instant = append(instant, id)
			}
		}
		mail = instant
	}
	var created []int64
	if err := s.tx.WithinTx(ctx, func(q db.Querier) error {
		var err error
		if len(inApp) > 0 {
			if created, err = s.repo.SaveForUsers(ctx, q, inApp, kind, title, body, link, dedupKey); err != nil {
				return err
			}
		}
		if len(mail) > 0 && s.publisher != nil {
			claimed, err := s.repo.ClaimEmailDeliveries(ctx, q, mail, kind, mailKey)
			if err != nil {
				return err
			}
			for _, id := range claimed {
				if err := s.publisher.Publish(ctx, q, notificationsdomain.EmailRequested{UserID: id, Kind: kind, Title: title, Body: body, Link: link, DedupKey: mailKey}); err != nil {
					return err
				}
			}
		}
		if len(daily) > 0 {
			if err := s.queueDigest(ctx, q, daily, kind, title, body, link, mailKey); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return 0, err
	}
	for _, id := range created {
		s.signal(ctx, id)
	}
	return len(created), nil
}

// createBatchSize — сколько получателей уведомления обрабатывается одной транзакцией.
const createBatchSize = 1000

// CreateForUsers создаёт одно и то же уведомление пачке пользователей: на тысячу
// получателей — один запрос колокольчика и одна транзакция, а не тысяча; каналы
// определяют настройки каждого (см. deliver). Идемпотентно по ключу. Возвращает число
// созданных строк колокольчика.
func (s *Service) CreateForUsers(ctx context.Context, userIDs []int64, kind, title, body string, link *string, dedupKey string) (int, error) {
	total := 0
	for start := 0; start < len(userIDs); start += createBatchSize {
		end := min(start+createBatchSize, len(userIDs))
		n, err := s.deliver(ctx, userIDs[start:end], kind, title, body, link, dedupKey)
		total += n
		if err != nil {
			return total, err
		}
	}
	return total, nil
}

// SaveSettings сохраняет настройки каналов по категориям (только присланные
// категории; остальные не меняются).
func (s *Service) SaveSettings(ctx context.Context, userID int64, prefs map[notificationsdomain.Category]notificationsdomain.Channels) error {
	return s.tx.WithinTx(ctx, func(q db.Querier) error {
		return s.repo.SavePreferences(ctx, q, userID, prefs)
	})
}

// MarkRead — идемпотентно: повторная отметка уже прочитанного уведомления
// просто ничего не делает, не ошибка (тот же принцип, что и Enroll).
func (s *Service) MarkRead(ctx context.Context, userID, id int64) error {
	n, err := s.repo.FindByID(ctx, id)
	if err != nil {
		return err
	}
	if n == nil {
		return apperr.NotFound("уведомление не найдено")
	}
	if n.UserID() != userID {
		return apperr.Forbidden("нет доступа к чужому уведомлению")
	}
	if n.ReadAt() != nil {
		return nil
	}
	if err := s.tx.WithinTx(ctx, func(q db.Querier) error {
		return s.repo.MarkRead(ctx, q, userID, id)
	}); err != nil {
		return err
	}
	// Другие открытые вкладки того же пользователя тоже гасят точку.
	s.signal(ctx, userID)
	return nil
}

func (s *Service) MarkAllRead(ctx context.Context, userID int64) error {
	if err := s.tx.WithinTx(ctx, func(q db.Querier) error {
		return s.repo.MarkAllRead(ctx, q, userID)
	}); err != nil {
		return err
	}
	s.signal(ctx, userID)
	return nil
}

// SendEmail отправляет письмо по событию notifications.EmailRequested. Вызывается
// подписчиком (канал почты). Условия проверяются на момент отправки, а не при
// публикации события: пользователь мог отключить письма, сменить или не подтвердить
// адрес. Письмо не уходит (статус skipped, без ошибки и без повторов), если почта у
// категории выключена, адрес не подтверждён или SMTP на сервере не настроен
// (mailer.ErrNotConfigured — не повод ретраить; пропущенное при ненастроенной почте
// задним числом не отправляется, когда SMTP подключат). Настоящая ошибка отправки
// возвращается — брокер повторит доставку.
func (s *Service) SendEmail(ctx context.Context, ev notificationsdomain.EmailRequested) error {
	skip := func(reason string) error {
		slog.Debug("notifications: письмо не отправлено", "user_id", ev.UserID, "kind", ev.Kind, "reason", reason)
		return s.repo.SetEmailDeliveryStatus(ctx, ev.UserID, ev.DedupKey, "skipped")
	}
	if category, ok := notificationsdomain.CategoryOf(ev.Kind); ok {
		prefs, err := s.repo.PreferencesFor(ctx, []int64{ev.UserID}, category)
		if err != nil {
			return err
		}
		channels := notificationsdomain.DefaultChannels(category)
		if p, set := prefs[ev.UserID]; set {
			channels = p
		}
		if !channels.Email {
			return skip("письма отключены")
		}
	}
	user, err := s.users.GetByID(ctx, ev.UserID)
	if err != nil {
		return err
	}
	if user == nil || user.Email == "" {
		return skip("нет адреса")
	}
	if !user.EmailVerified {
		return skip("почта не подтверждена")
	}

	link := ""
	if ev.Link != nil && strings.HasPrefix(*ev.Link, "/") {
		link = s.webURL + *ev.Link
	}
	subject, msg := mailer.Notification(ev.Title, ev.Body, link, s.webURL+"/profile?section=notifications")
	if err := s.mailer.Send(ctx, user.Email, subject, msg); err != nil {
		if errors.Is(err, mailer.ErrNotConfigured) {
			return skip("SMTP не настроен")
		}
		return err
	}
	return s.repo.SetEmailDeliveryStatus(ctx, ev.UserID, ev.DedupKey, "sent")
}

// queueDigest ставит уведомление в очередь дайджеста и назначает отправку на ближайшее
// утро по поясу каждого получателя (на одно утро — одно событие, сколько бы пунктов ни
// накопилось). Всё в транзакции q: пункт и расписание появляются вместе.
func (s *Service) queueDigest(ctx context.Context, q db.Querier, userIDs []int64, kind, title, body string, link *string, key string) error {
	queued, err := s.repo.QueueDigest(ctx, q, userIDs, kind, title, body, link, key)
	if err != nil || len(queued) == 0 {
		return err
	}
	settings, err := s.repo.EmailSettingsFor(ctx, queued)
	if err != nil {
		return err
	}
	now := time.Now()
	for _, id := range queued {
		if err := s.digests.Schedule(ctx, q, id, notificationsdomain.NextDigestTime(now, settings[id].Timezone)); err != nil {
			return err
		}
	}
	return nil
}

// digestLimit — сколько пунктов попадает в одно письмо (остальное — в следующее утро не
// переносится: за сутки столько не набирается, а лишнее лучше отметить отправленным).
const digestLimit = 100

// SendDigest собирает накопленные пункты пользователя в одно письмо. Вызывается по
// событию DigestDue. Условия те же, что у одиночных писем, и проверяются на момент
// отправки: адрес подтверждён, SMTP настроен; иначе пункты помечаются пропущенными (без
// ошибки и без повторов — задним числом не отправляются). Настоящий сбой SMTP —
// ошибка, брокер повторит, пункты остаются ожидающими. Пустая очередь — ничего не делает.
func (s *Service) SendDigest(ctx context.Context, userID int64) error {
	items, err := s.repo.PendingDigest(ctx, userID, digestLimit)
	if err != nil || len(items) == 0 {
		return err
	}
	ids := make([]int64, len(items))
	for i, it := range items {
		ids[i] = it.ID
	}
	skip := func(reason string) error {
		slog.Debug("notifications: дайджест не отправлен", "user_id", userID, "reason", reason)
		return s.repo.SetDigestStatus(ctx, ids, "skipped")
	}
	user, err := s.users.GetByID(ctx, userID)
	if err != nil {
		return err
	}
	if user == nil || user.Email == "" {
		return skip("нет адреса")
	}
	if !user.EmailVerified {
		return skip("почта не подтверждена")
	}
	lines := make([]mailer.DigestLine, len(items))
	for i, it := range items {
		lines[i] = mailer.DigestLine{Title: it.Title, Body: it.Body}
		if it.Link != nil && strings.HasPrefix(*it.Link, "/") {
			lines[i].URL = s.webURL + *it.Link
		}
	}
	subject, msg := mailer.Digest(lines, s.webURL+"/profile?section=notifications")
	if err := s.mailer.Send(ctx, user.Email, subject, msg); err != nil {
		if errors.Is(err, mailer.ErrNotConfigured) {
			return skip("SMTP не настроен")
		}
		return err
	}
	return s.repo.SetDigestStatus(ctx, ids, "sent")
}

// SaveEmailSettings меняет режим почты и/или пояс; nil — оставить прежнее. Неверный
// режим или пояс — 400.
func (s *Service) SaveEmailSettings(ctx context.Context, userID int64, mode, timezone *string) error {
	if mode != nil && !notificationsdomain.ValidMode(*mode) {
		return apperr.Invalid("неизвестный режим почты")
	}
	if timezone != nil && !notificationsdomain.ValidTimezone(*timezone) {
		return apperr.Invalid("неизвестный часовой пояс")
	}
	return s.tx.WithinTx(ctx, func(q db.Querier) error {
		cur, err := s.repo.EmailSettingsFor(ctx, []int64{userID})
		if err != nil {
			return err
		}
		st, ok := cur[userID]
		if !ok {
			st = notificationsdomain.DefaultEmailSettings()
		}
		if mode != nil {
			st.Mode = notificationsdomain.EmailMode(*mode)
		}
		if timezone != nil {
			st.Timezone = *timezone
		}
		return s.repo.SaveEmailSettings(ctx, q, userID, st)
	})
}
