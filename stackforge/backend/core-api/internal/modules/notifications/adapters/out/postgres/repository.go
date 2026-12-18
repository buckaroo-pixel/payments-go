// Package postgres — реализация notificationsport.Repository поверх
// Postgres.
package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	notificationsport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/notifications/application/port"
	notificationsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/notifications/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
)

type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

var _ notificationsport.Repository = (*Repository)(nil)

// Save — уведомление после создания неизменяемо (кроме read_at, который
// меняют MarkRead/MarkAllRead отдельными точечными UPDATE, не через Save),
// поэтому только INSERT.
func (r *Repository) Save(ctx context.Context, q db.Querier, n *notificationsdomain.Notification) (bool, error) {
	const query = `
		INSERT INTO core.notifications (user_id, kind, title, body, link, dedup_key)
		VALUES ($1, $2, $3, $4, $5, NULLIF($6, ''))
		ON CONFLICT (user_id, dedup_key) WHERE dedup_key IS NOT NULL DO NOTHING
		RETURNING id, created_at`
	var id int64
	var createdAt time.Time
	err := q.QueryRow(ctx, query, n.UserID(), n.Kind(), n.Title(), n.Body(), n.Link(), n.DedupKey()).Scan(&id, &createdAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("создание уведомления: %w", err)
	}
	n.MarkPersisted(id, createdAt)
	return true, nil
}

// SaveForUsers — см. application/port: одна вставка на пачку получателей.
func (r *Repository) SaveForUsers(ctx context.Context, q db.Querier, userIDs []int64, kind, title, body string, link *string, dedupKey string) ([]int64, error) {
	if len(userIDs) == 0 {
		return nil, nil
	}
	rows, err := q.Query(ctx, `
		INSERT INTO core.notifications (user_id, kind, title, body, link, dedup_key)
		SELECT u, $2, $3, $4, $5, NULLIF($6, '') FROM unnest($1::bigint[]) AS u
		ON CONFLICT (user_id, dedup_key) WHERE dedup_key IS NOT NULL DO NOTHING
		RETURNING user_id`, userIDs, kind, title, body, link, dedupKey)
	if err != nil {
		return nil, fmt.Errorf("создание уведомлений пачкой: %w", err)
	}
	defer rows.Close()
	created := make([]int64, 0, len(userIDs))
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("чтение созданных уведомлений: %w", err)
		}
		created = append(created, id)
	}
	return created, rows.Err()
}

func (r *Repository) FindByID(ctx context.Context, id int64) (*notificationsdomain.Notification, error) {
	const query = `
		SELECT id, user_id, kind, title, body, link, read_at, created_at
		FROM core.notifications
		WHERE id = $1`
	var nid, userID int64
	var kind, title, body string
	var link *string
	var readAt *time.Time
	var createdAt time.Time
	err := r.pool.QueryRow(ctx, query, id).
		Scan(&nid, &userID, &kind, &title, &body, &link, &readAt, &createdAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("чтение уведомления %d: %w", id, err)
	}
	return notificationsdomain.Hydrate(nid, userID, kind, title, body, link, readAt, createdAt), nil
}

// ListByUser — keyset (cursor), не OFFSET, по тем же причинам, что
// enrollment/submissions (см. internal/pagination) — история уведомлений
// активного пользователя растёт без ограничения.
func (r *Repository) ListByUser(ctx context.Context, userID int64, limit int, cursor int64) ([]*notificationsdomain.Notification, int, error) {
	const countQuery = `SELECT count(*) FROM core.notifications WHERE user_id = $1`
	var total int
	if err := r.pool.QueryRow(ctx, countQuery, userID).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("подсчёт уведомлений пользователя %d: %w", userID, err)
	}

	const query = `
		SELECT id, user_id, kind, title, body, link, read_at, created_at
		FROM core.notifications
		WHERE user_id = $1 AND ($3 = 0 OR id < $3)
		ORDER BY id DESC
		LIMIT $2`
	rows, err := r.pool.Query(ctx, query, userID, limit, cursor)
	if err != nil {
		return nil, 0, fmt.Errorf("список уведомлений пользователя %d: %w", userID, err)
	}
	defer rows.Close()

	var list []*notificationsdomain.Notification
	for rows.Next() {
		var id, uid int64
		var kind, title, body string
		var link *string
		var readAt *time.Time
		var createdAt time.Time
		if err := rows.Scan(&id, &uid, &kind, &title, &body, &link, &readAt, &createdAt); err != nil {
			return nil, 0, fmt.Errorf("чтение уведомления: %w", err)
		}
		list = append(list, notificationsdomain.Hydrate(id, uid, kind, title, body, link, readAt, createdAt))
	}
	return list, total, rows.Err()
}

func (r *Repository) CountUnread(ctx context.Context, userID int64) (int, error) {
	const query = `SELECT count(*) FROM core.notifications WHERE user_id = $1 AND read_at IS NULL`
	var count int
	if err := r.pool.QueryRow(ctx, query, userID).Scan(&count); err != nil {
		return 0, fmt.Errorf("подсчёт непрочитанных уведомлений пользователя %d: %w", userID, err)
	}
	return count, nil
}

// MarkRead — точечный UPDATE по id; user_id в условии — страховка на случай,
// если проверка владельца в application.MarkRead когда-нибудь пропадёт.
func (r *Repository) MarkRead(ctx context.Context, q db.Querier, userID, id int64) error {
	const query = `UPDATE core.notifications SET read_at = now() WHERE id = $1 AND user_id = $2`
	if _, err := q.Exec(ctx, query, id, userID); err != nil {
		return fmt.Errorf("отметка уведомления %d прочитанным: %w", id, err)
	}
	return nil
}

func (r *Repository) MarkAllRead(ctx context.Context, q db.Querier, userID int64) error {
	const query = `UPDATE core.notifications SET read_at = now() WHERE user_id = $1 AND read_at IS NULL`
	if _, err := q.Exec(ctx, query, userID); err != nil {
		return fmt.Errorf("отметка всех уведомлений пользователя %d прочитанными: %w", userID, err)
	}
	return nil
}

// ListPreferences — см. application/port.
func (r *Repository) ListPreferences(ctx context.Context, userID int64) (map[notificationsdomain.Category]notificationsdomain.Channels, error) {
	rows, err := r.pool.Query(ctx, `SELECT category, in_app, email FROM core.notification_preferences WHERE user_id = $1`, userID)
	if err != nil {
		return nil, fmt.Errorf("настройки уведомлений пользователя %d: %w", userID, err)
	}
	defer rows.Close()
	out := make(map[notificationsdomain.Category]notificationsdomain.Channels)
	for rows.Next() {
		var c string
		var ch notificationsdomain.Channels
		if err := rows.Scan(&c, &ch.InApp, &ch.Email); err != nil {
			return nil, fmt.Errorf("чтение настройки уведомлений: %w", err)
		}
		out[notificationsdomain.Category(c)] = ch
	}
	return out, rows.Err()
}

func (r *Repository) PreferencesFor(ctx context.Context, userIDs []int64, category notificationsdomain.Category) (map[int64]notificationsdomain.Channels, error) {
	out := make(map[int64]notificationsdomain.Channels)
	if len(userIDs) == 0 {
		return out, nil
	}
	rows, err := r.pool.Query(ctx, `SELECT user_id, in_app, email FROM core.notification_preferences WHERE category = $2 AND user_id = ANY($1)`, userIDs, string(category))
	if err != nil {
		return nil, fmt.Errorf("настройки категории %s: %w", category, err)
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var ch notificationsdomain.Channels
		if err := rows.Scan(&id, &ch.InApp, &ch.Email); err != nil {
			return nil, fmt.Errorf("чтение настройки категории: %w", err)
		}
		out[id] = ch
	}
	return out, rows.Err()
}

func (r *Repository) SavePreferences(ctx context.Context, q db.Querier, userID int64, prefs map[notificationsdomain.Category]notificationsdomain.Channels) error {
	for c, ch := range prefs {
		if _, err := q.Exec(ctx, `
			INSERT INTO core.notification_preferences (user_id, category, in_app, email) VALUES ($1, $2, $3, $4)
			ON CONFLICT (user_id, category) DO UPDATE SET in_app = EXCLUDED.in_app, email = EXCLUDED.email`,
			userID, string(c), ch.InApp, ch.Email); err != nil {
			return fmt.Errorf("сохранение настройки %s: %w", c, err)
		}
	}
	return nil
}

func (r *Repository) ClaimEmailDeliveries(ctx context.Context, q db.Querier, userIDs []int64, kind, dedupKey string) ([]int64, error) {
	if len(userIDs) == 0 {
		return nil, nil
	}
	rows, err := q.Query(ctx, `
		INSERT INTO core.email_deliveries (user_id, dedup_key, kind)
		SELECT u, $2, $3 FROM unnest($1::bigint[]) AS u
		ON CONFLICT (user_id, dedup_key) DO NOTHING
		RETURNING user_id`, userIDs, dedupKey, kind)
	if err != nil {
		return nil, fmt.Errorf("журнал почтовых уведомлений: %w", err)
	}
	defer rows.Close()
	claimed := make([]int64, 0, len(userIDs))
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("чтение журнала почтовых уведомлений: %w", err)
		}
		claimed = append(claimed, id)
	}
	return claimed, rows.Err()
}

func (r *Repository) SetEmailDeliveryStatus(ctx context.Context, userID int64, dedupKey, status string) error {
	if _, err := r.pool.Exec(ctx, `
		UPDATE core.email_deliveries SET status = $3, sent_at = CASE WHEN $3 = 'sent' THEN now() ELSE sent_at END
		WHERE user_id = $1 AND dedup_key = $2`, userID, dedupKey, status); err != nil {
		return fmt.Errorf("статус письма пользователю %d: %w", userID, err)
	}
	return nil
}

func (r *Repository) EmailSettingsFor(ctx context.Context, userIDs []int64) (map[int64]notificationsdomain.EmailSettings, error) {
	out := make(map[int64]notificationsdomain.EmailSettings)
	if len(userIDs) == 0 {
		return out, nil
	}
	rows, err := r.pool.Query(ctx, `SELECT user_id, email_mode, timezone FROM core.notification_settings WHERE user_id = ANY($1)`, userIDs)
	if err != nil {
		return nil, fmt.Errorf("режим почты: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var mode, tz string
		if err := rows.Scan(&id, &mode, &tz); err != nil {
			return nil, fmt.Errorf("чтение режима почты: %w", err)
		}
		out[id] = notificationsdomain.EmailSettings{Mode: notificationsdomain.EmailMode(mode), Timezone: tz}
	}
	return out, rows.Err()
}

func (r *Repository) SaveEmailSettings(ctx context.Context, q db.Querier, userID int64, s notificationsdomain.EmailSettings) error {
	if _, err := q.Exec(ctx, `
		INSERT INTO core.notification_settings (user_id, email_mode, timezone) VALUES ($1, $2, $3)
		ON CONFLICT (user_id) DO UPDATE SET email_mode = EXCLUDED.email_mode, timezone = EXCLUDED.timezone`,
		userID, string(s.Mode), s.Timezone); err != nil {
		return fmt.Errorf("сохранение режима почты: %w", err)
	}
	return nil
}

func (r *Repository) QueueDigest(ctx context.Context, q db.Querier, userIDs []int64, kind, title, body string, link *string, dedupKey string) ([]int64, error) {
	if len(userIDs) == 0 {
		return nil, nil
	}
	rows, err := q.Query(ctx, `
		INSERT INTO core.email_digest_items (user_id, dedup_key, kind, title, body, link)
		SELECT u, $2, $3, $4, $5, $6 FROM unnest($1::bigint[]) AS u
		ON CONFLICT (user_id, dedup_key) DO NOTHING
		RETURNING user_id`, userIDs, dedupKey, kind, title, body, link)
	if err != nil {
		return nil, fmt.Errorf("очередь дайджеста: %w", err)
	}
	defer rows.Close()
	queued := make([]int64, 0, len(userIDs))
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("чтение очереди дайджеста: %w", err)
		}
		queued = append(queued, id)
	}
	return queued, rows.Err()
}

func (r *Repository) PendingDigest(ctx context.Context, userID int64, limit int) ([]notificationsdomain.DigestItem, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, kind, title, body, link, created_at FROM core.email_digest_items
		WHERE user_id = $1 AND status = 'pending' ORDER BY id LIMIT $2`, userID, limit)
	if err != nil {
		return nil, fmt.Errorf("пункты дайджеста пользователя %d: %w", userID, err)
	}
	defer rows.Close()
	var out []notificationsdomain.DigestItem
	for rows.Next() {
		var it notificationsdomain.DigestItem
		if err := rows.Scan(&it.ID, &it.Kind, &it.Title, &it.Body, &it.Link, &it.CreatedAt); err != nil {
			return nil, fmt.Errorf("чтение пункта дайджеста: %w", err)
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

func (r *Repository) SetDigestStatus(ctx context.Context, ids []int64, status string) error {
	if len(ids) == 0 {
		return nil
	}
	if _, err := r.pool.Exec(ctx, `UPDATE core.email_digest_items SET status = $2 WHERE id = ANY($1) AND status = 'pending'`, ids, status); err != nil {
		return fmt.Errorf("статус пунктов дайджеста: %w", err)
	}
	return nil
}
