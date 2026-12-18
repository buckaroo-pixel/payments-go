// Package port — интерфейсы, которые нужны application-слою notifications.
package port

import (
	"context"
	"time"

	notificationsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/notifications/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/event"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/mailer"
)

type Repository interface {
	// Save — уведомление с уже записанным ключом дедупликации пропускается:
	// inserted=false, n остаётся без id.
	Save(ctx context.Context, q db.Querier, n *notificationsdomain.Notification) (inserted bool, err error)
	// SaveForUsers — одно и то же уведомление (вид, текст, ссылка, ключ) нескольким
	// пользователям одной вставкой; пользователи, у которых уведомление с этим ключом уже
	// есть, пропускаются. Возвращает id пользователей, которым оно действительно создано.
	SaveForUsers(ctx context.Context, q db.Querier, userIDs []int64, kind, title, body string, link *string, dedupKey string) ([]int64, error)

	// ListPreferences — настройки пользователя по категориям (только изменённые).
	ListPreferences(ctx context.Context, userID int64) (map[notificationsdomain.Category]notificationsdomain.Channels, error)
	// PreferencesFor — настройки категории у набора пользователей; у кого записи
	// нет, в карте его нет (действуют значения по умолчанию).
	PreferencesFor(ctx context.Context, userIDs []int64, category notificationsdomain.Category) (map[int64]notificationsdomain.Channels, error)
	// SavePreferences сохраняет настройки категорий пользователя (upsert).
	SavePreferences(ctx context.Context, q db.Querier, userID int64, prefs map[notificationsdomain.Category]notificationsdomain.Channels) error
	// ClaimEmailDeliveries записывает в журнал почтовых уведомлений тех из userIDs, кому
	// письмо по этому ключу ещё не ставилось, и возвращает их; повтор — пусто.
	ClaimEmailDeliveries(ctx context.Context, q db.Querier, userIDs []int64, kind, dedupKey string) ([]int64, error)
	// EmailSettingsFor — режим почты и пояс у набора пользователей; кого нет в карте,
	// у того значения по умолчанию.
	EmailSettingsFor(ctx context.Context, userIDs []int64) (map[int64]notificationsdomain.EmailSettings, error)
	// SaveEmailSettings сохраняет режим почты и пояс пользователя (upsert).
	SaveEmailSettings(ctx context.Context, q db.Querier, userID int64, s notificationsdomain.EmailSettings) error
	// QueueDigest ставит уведомление в очередь дайджеста пользователей; повтор с тем же
	// ключом пункт не дублирует. Возвращает id тех, кому пункт добавлен.
	QueueDigest(ctx context.Context, q db.Querier, userIDs []int64, kind, title, body string, link *string, dedupKey string) ([]int64, error)
	// PendingDigest — ожидающие пункты дайджеста пользователя, старые первыми.
	PendingDigest(ctx context.Context, userID int64, limit int) ([]notificationsdomain.DigestItem, error)
	// SetDigestStatus отмечает исход отправки пунктов (sent | skipped).
	SetDigestStatus(ctx context.Context, ids []int64, status string) error
	// SetEmailDeliveryStatus отмечает исход отправки письма.
	SetEmailDeliveryStatus(ctx context.Context, userID int64, dedupKey, status string) error
	FindByID(ctx context.Context, id int64) (*notificationsdomain.Notification, error)
	ListByUser(ctx context.Context, userID int64, limit int, cursor int64) ([]*notificationsdomain.Notification, int, error)
	CountUnread(ctx context.Context, userID int64) (int, error)
	MarkRead(ctx context.Context, q db.Querier, userID, id int64) error
	MarkAllRead(ctx context.Context, q db.Querier, userID int64) error
}

// Course — то, что notifications знает о курсе: название. Собственный тип
// модуля, чужой доменный тип сюда не протекает (см. platform/composition/bridge).
type Course struct {
	Title string
}

// CourseReader, TaskReader, UserReader — узкие read-порты: события, из
// которых собираются уведомления, "сухие" (только id) — обогащение до
// человекочитаемого текста ("«Python» " вместо course_id=3) делает
// подписчик (см. adapters/in/consumer), а не сами домены-источники события.
type CourseReader interface {
	Get(ctx context.Context, id int64) (*Course, error)
}

// Task — то, что notifications знает о задаче: название для текста.
type Task struct {
	Title string
}

// TaskReader — узкий порт на задачи.
type TaskReader interface {
	Get(ctx context.Context, id int64) (*Task, error)
}

// User — то, что notifications знает о пользователе: отображаемое имя. Собственный тип
// модуля, чужой доменный тип сюда не протекает (см. platform/composition/bridge).
// Отсутствующий пользователь — nil без ошибки.
type User struct {
	DisplayName string
	// Email и EmailVerified — для письма: на неподтверждённый адрес уведомления не
	// шлём (опечатка в адресе превратила бы платформу в источник спама).
	Email         string
	EmailVerified bool
}

type UserReader interface {
	GetByID(ctx context.Context, id int64) (*User, error)
}

// Signaler — канал «у пользователя изменились уведомления» между процессами:
// уведомления создают и worker (подписчики событий), и core-api (заметка
// преподавателя), а поток в браузер держит core-api. Сигнал без данных —
// клиент по нему сам перечитывает список, источник истины остаётся в Postgres.
type Signaler interface {
	Signal(ctx context.Context, userID int64) error
	// Subscribe возвращает канал сигналов для userID и функцию отписки.
	Subscribe(userID int64) (<-chan struct{}, func())
}

// ReminderTargets — кому и о чём напомнить по расписанию потока (определяет groups на
// момент срабатывания напоминания).
type ReminderTargets struct {
	GroupName   string
	CourseID    int64
	LessonTitle string
	UserIDs     []int64
}

// ReminderAudience — определение получателей напоминания; nil — напоминать уже не о
// чем (расписание изменилось, урок скрыт, все сдали). Мост к groups.
type ReminderAudience interface {
	Audience(ctx context.Context, groupID, lessonID int64, kind string, at time.Time) (*ReminderTargets, error)
}

// EventPublisher — публикация доменных событий через outbox (в транзакции q).
type EventPublisher interface {
	Publish(ctx context.Context, q db.Querier, e event.Event) error
}

// Mailer — отправка письма (platform/mailer); без SMTP_HOST отправка возвращает
// mailer.ErrNotConfigured, и это не поломка.
type Mailer interface {
	Send(ctx context.Context, to, subject string, msg mailer.Message) error
}

// DigestScheduler — постановка отправки дайджеста на назначенное время (в транзакции q).
// Идемпотентна: на одно «утро» одного пользователя событие одно.
type DigestScheduler interface {
	Schedule(ctx context.Context, q db.Querier, userID int64, at time.Time) error
}
