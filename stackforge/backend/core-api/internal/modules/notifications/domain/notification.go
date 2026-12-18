// Package domain — уведомления пользователя в приложении (колокольчик в
// шапке). Терминальный потребитель уже надёжно доставленных доменных
// событий (RabbitMQ + transactional outbox, см. platform/broker) — сам свой
// outbox не заводит, событий дальше не публикует.
package domain

import "time"

// Notification — агрегат. Поля приватные, меняется только readAt (точечным
// UPDATE вне агрегата, см. application) — само уведомление после создания
// неизменяемо.
type Notification struct {
	id        int64
	userID    int64
	kind      string
	title     string
	body      string
	link      *string
	readAt    *time.Time
	createdAt time.Time
	// dedupKey — ключ идемпотентности создания (см. NewNotification); на
	// чтении не нужен и не гидрируется.
	dedupKey string
}

// NewNotification — dedupKey: одно уведомление на ключ у пользователя
// (core.notifications, уникальный индекс по (user_id, dedup_key)) —
// повторная доставка породившего события или повтор запроса не дают
// второй строки в колокольчике. Пустой ключ — без дедупликации.
func NewNotification(userID int64, kind, title, body string, link *string, dedupKey string) *Notification {
	return &Notification{userID: userID, kind: kind, title: title, body: body, link: link, dedupKey: dedupKey}
}

// EventKey — ключ уведомления, порождённого доменным событием: id события
// уникален и одинаков при каждой повторной доставке.
func EventKey(eventID string) string { return "event:" + eventID }

// Hydrate реконструирует Notification из уже персистентного состояния
// (SELECT-путь адаптера).
func Hydrate(id, userID int64, kind, title, body string, link *string, readAt *time.Time, createdAt time.Time) *Notification {
	return &Notification{id: id, userID: userID, kind: kind, title: title, body: body, link: link, readAt: readAt, createdAt: createdAt}
}

// MarkPersisted — заносит id/createdAt, сгенерированные БД при INSERT.
func (n *Notification) MarkPersisted(id int64, createdAt time.Time) {
	n.id = id
	n.createdAt = createdAt
}

func (n *Notification) ID() int64            { return n.id }
func (n *Notification) DedupKey() string     { return n.dedupKey }
func (n *Notification) UserID() int64        { return n.userID }
func (n *Notification) Kind() string         { return n.kind }
func (n *Notification) Title() string        { return n.title }
func (n *Notification) Body() string         { return n.body }
func (n *Notification) Link() *string        { return n.link }
func (n *Notification) ReadAt() *time.Time   { return n.readAt }
func (n *Notification) CreatedAt() time.Time { return n.createdAt }
