// Package postgres — хранение тредов и сообщений Stacky в
// core.assistant_threads/assistant_messages.
package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	assistantport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/assistant/application/port"
	assistantdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/assistant/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
)

type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

var _ assistantport.Repository = (*Repository)(nil)

func (r *Repository) SaveThread(ctx context.Context, q db.Querier, t *assistantdomain.Thread) error {
	if t.ID() == 0 {
		var id int64
		var createdAt, updatedAt time.Time
		err := q.QueryRow(ctx, `
			INSERT INTO core.assistant_threads (user_id, title, pinned)
			VALUES ($1, $2, $3)
			RETURNING id, created_at, updated_at`,
			t.UserID(), t.Title(), t.Pinned()).Scan(&id, &createdAt, &updatedAt)
		if err != nil {
			return fmt.Errorf("создание треда Stacky: %w", err)
		}
		t.MarkPersisted(id, createdAt, updatedAt)
		return nil
	}
	var updatedAt time.Time
	err := q.QueryRow(ctx, `
		UPDATE core.assistant_threads SET title = $2, updated_at = $3, pinned = $4
		WHERE id = $1
		RETURNING updated_at`, t.ID(), t.Title(), t.UpdatedAt(), t.Pinned()).Scan(&updatedAt)
	if err != nil {
		return fmt.Errorf("обновление треда Stacky %d: %w", t.ID(), err)
	}
	t.MarkPersisted(t.ID(), t.CreatedAt(), updatedAt)
	return nil
}

func (r *Repository) FindThread(ctx context.Context, id int64) (*assistantdomain.Thread, error) {
	var userID int64
	var title string
	var pinned bool
	var createdAt, updatedAt time.Time
	err := r.pool.QueryRow(ctx, `SELECT user_id, title, pinned, created_at, updated_at FROM core.assistant_threads WHERE id = $1`, id).
		Scan(&userID, &title, &pinned, &createdAt, &updatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("тред Stacky %d: %w", id, err)
	}
	return assistantdomain.HydrateThread(id, userID, title, pinned, createdAt, updatedAt), nil
}

func (r *Repository) DeleteThread(ctx context.Context, id int64) error {
	// Сообщения треда удаляются вместе с ним (ON DELETE CASCADE).
	if _, err := r.pool.Exec(ctx, `DELETE FROM core.assistant_threads WHERE id = $1`, id); err != nil {
		return fmt.Errorf("удаление треда Stacky %d: %w", id, err)
	}
	return nil
}

// DeleteThreadsByUser — массовое удаление одним запросом; владелец проверяется
// в самом условии, поэтому чужой id просто не попадёт в RETURNING.
func (r *Repository) DeleteThreadsByUser(ctx context.Context, userID int64, ids []int64) ([]int64, error) {
	rows, err := r.pool.Query(ctx,
		`DELETE FROM core.assistant_threads WHERE user_id = $1 AND id = ANY($2) RETURNING id`, userID, ids)
	if err != nil {
		return nil, fmt.Errorf("массовое удаление тредов Stacky: %w", err)
	}
	defer rows.Close()
	deleted := make([]int64, 0, len(ids))
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("массовое удаление тредов Stacky: %w", err)
		}
		deleted = append(deleted, id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("массовое удаление тредов Stacky: %w", err)
	}
	return deleted, nil
}

// SetPinnedByUser — массовое закрепление одним запросом; владелец проверяется
// в условии. updated_at не меняется — закрепление не активность.
func (r *Repository) SetPinnedByUser(ctx context.Context, userID int64, ids []int64, pinned bool) ([]int64, error) {
	rows, err := r.pool.Query(ctx,
		`UPDATE core.assistant_threads SET pinned = $3 WHERE user_id = $1 AND id = ANY($2) RETURNING id`, userID, ids, pinned)
	if err != nil {
		return nil, fmt.Errorf("массовое закрепление тредов Stacky: %w", err)
	}
	defer rows.Close()
	changed := make([]int64, 0, len(ids))
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("массовое закрепление тредов Stacky: %w", err)
		}
		changed = append(changed, id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("массовое закрепление тредов Stacky: %w", err)
	}
	return changed, nil
}

// ListThreadsByUser — страница тредов: закреплённые сверху, внутри —
// последняя активность сверху. Курсор — id треда с предыдущей страницы:
// позиция восстанавливается по тройке (pinned, updated_at, id) этой строки
// (составной keyset поверх обычного id-курсора — сравнение по этой тройке
// использует assistant_threads_user_updated_idx).
func (r *Repository) ListThreadsByUser(ctx context.Context, userID int64, limit int, cursor int64) ([]*assistantdomain.Thread, int, error) {
	var total int
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM core.assistant_threads WHERE user_id = $1`, userID).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("подсчёт тредов Stacky: %w", err)
	}

	rows, err := r.pool.Query(ctx, `
		SELECT id, user_id, title, pinned, created_at, updated_at
		FROM core.assistant_threads t
		WHERE user_id = $1
		  AND ($3::bigint = 0 OR (t.pinned, t.updated_at, t.id) < (SELECT pinned, updated_at, id FROM core.assistant_threads WHERE id = $3))
		ORDER BY t.pinned DESC, t.updated_at DESC, t.id DESC
		LIMIT $2`, userID, limit, cursor)
	if err != nil {
		return nil, 0, fmt.Errorf("список тредов Stacky: %w", err)
	}
	defer rows.Close()

	list := make([]*assistantdomain.Thread, 0)
	for rows.Next() {
		var id, uid int64
		var title string
		var pinned bool
		var createdAt, updatedAt time.Time
		if err := rows.Scan(&id, &uid, &title, &pinned, &createdAt, &updatedAt); err != nil {
			return nil, 0, fmt.Errorf("чтение треда Stacky: %w", err)
		}
		list = append(list, assistantdomain.HydrateThread(id, uid, title, pinned, createdAt, updatedAt))
	}
	return list, total, rows.Err()
}

// assistantMessageLockSpace — своё пространство advisory-блокировок,
// отдельное от остальных модулей (см. demoRequestLockSpace=17043,
// commentLockSpace=17016, duelRatingLockSpace=17017 и т.д.).
const assistantMessageLockSpace = 17057

// messageRepeatWindow — повтор того же (thread_id, role, content) в этом
// окне возвращает уже сохранённую строку, а не создаёт вторую: короче, чем
// у comments (минута) — здесь цель погасить дубль от двойного клика/ретрая
// во время медленного стрима, не содержательный повтор вопроса позже.
const messageRepeatWindow = 10 * time.Second

func (r *Repository) SaveMessage(ctx context.Context, q db.Querier, m *assistantdomain.Message) error {
	if _, err := q.Exec(ctx, `SELECT pg_advisory_xact_lock($1, hashtext($2::bigint || ':' || $3))`,
		assistantMessageLockSpace, m.ThreadID(), string(m.Role())); err != nil {
		return fmt.Errorf("блокировка сообщений треда %d: %w", m.ThreadID(), err)
	}

	var id int64
	var createdAt time.Time
	err := q.QueryRow(ctx, `
		SELECT id, created_at FROM core.assistant_messages
		WHERE thread_id = $1 AND role = $2 AND content = $3
		  AND created_at > now() - make_interval(secs => $4)
		ORDER BY id DESC LIMIT 1`,
		m.ThreadID(), string(m.Role()), m.Content(), messageRepeatWindow.Seconds()).Scan(&id, &createdAt)
	if err == nil {
		m.MarkPersisted(id, createdAt)
		return nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("поиск повтора сообщения треда %d: %w", m.ThreadID(), err)
	}

	steps, err := marshalSteps(m.Steps())
	if err != nil {
		return err
	}
	err = q.QueryRow(ctx, `
		INSERT INTO core.assistant_messages (thread_id, role, content, steps)
		VALUES ($1, $2, $3, $4)
		RETURNING id, created_at`,
		m.ThreadID(), string(m.Role()), m.Content(), steps).Scan(&id, &createdAt)
	if err != nil {
		return fmt.Errorf("сохранение сообщения треда %d: %w", m.ThreadID(), err)
	}
	m.MarkPersisted(id, createdAt)
	return nil
}

func (r *Repository) FindMessage(ctx context.Context, id int64) (*assistantdomain.Message, error) {
	var threadID int64
	var role, content string
	var rawSteps []byte
	var createdAt time.Time
	err := r.pool.QueryRow(ctx,
		`SELECT thread_id, role, content, steps, created_at FROM core.assistant_messages WHERE id = $1`, id).
		Scan(&threadID, &role, &content, &rawSteps, &createdAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("сообщение Stacky %d: %w", id, err)
	}
	steps, err := unmarshalSteps(rawSteps)
	if err != nil {
		return nil, err
	}
	return assistantdomain.HydrateMessage(id, threadID, assistantdomain.Role(role), content, createdAt).WithSteps(steps), nil
}

func (r *Repository) DeleteMessagesFrom(ctx context.Context, q db.Querier, threadID, fromID int64) error {
	if _, err := q.Exec(ctx,
		`DELETE FROM core.assistant_messages WHERE thread_id = $1 AND id >= $2`, threadID, fromID); err != nil {
		return fmt.Errorf("удаление хвоста треда %d с сообщения %d: %w", threadID, fromID, err)
	}
	return nil
}

func (r *Repository) ListMessagesByThread(ctx context.Context, threadID int64, limit int, cursor int64) ([]*assistantdomain.Message, int, error) {
	var total int
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM core.assistant_messages WHERE thread_id = $1`, threadID).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("подсчёт сообщений треда %d: %w", threadID, err)
	}

	rows, err := r.pool.Query(ctx, `
		SELECT id, role, content, steps, created_at FROM core.assistant_messages
		WHERE thread_id = $1 AND ($3::bigint = 0 OR id < $3)
		ORDER BY id DESC
		LIMIT $2`, threadID, limit, cursor)
	if err != nil {
		return nil, 0, fmt.Errorf("история треда %d: %w", threadID, err)
	}
	list, err := scanMessages(rows, threadID)
	return list, total, err
}

// RecentMessages — последние limit сообщений треда в хронологическом
// порядке (контекстное окно для LLM): читаем id DESC (дёшево по индексу) и
// разворачиваем в Go.
func (r *Repository) RecentMessages(ctx context.Context, threadID int64, limit int) ([]*assistantdomain.Message, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, role, content, steps, created_at FROM core.assistant_messages
		WHERE thread_id = $1
		ORDER BY id DESC
		LIMIT $2`, threadID, limit)
	if err != nil {
		return nil, fmt.Errorf("контекст треда %d: %w", threadID, err)
	}
	list, err := scanMessages(rows, threadID)
	if err != nil {
		return nil, err
	}
	for i, j := 0, len(list)-1; i < j; i, j = i+1, j-1 {
		list[i], list[j] = list[j], list[i]
	}
	return list, nil
}

func scanMessages(rows pgx.Rows, threadID int64) ([]*assistantdomain.Message, error) {
	defer rows.Close()
	list := make([]*assistantdomain.Message, 0)
	for rows.Next() {
		var id int64
		var role string
		var content string
		var rawSteps []byte
		var createdAt time.Time
		if err := rows.Scan(&id, &role, &content, &rawSteps, &createdAt); err != nil {
			return nil, fmt.Errorf("чтение сообщения треда %d: %w", threadID, err)
		}
		steps, err := unmarshalSteps(rawSteps)
		if err != nil {
			return nil, err
		}
		list = append(list, assistantdomain.HydrateMessage(id, threadID, assistantdomain.Role(role), content, createdAt).WithSteps(steps))
	}
	return list, rows.Err()
}
