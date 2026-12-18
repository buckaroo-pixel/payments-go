// Package postgres — реализация sandboxsessionsport.Repository поверх
// Postgres.
package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	sandboxsessionsport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/sandboxsessions/application/port"
	sandboxsessionsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/sandboxsessions/domain"
)

type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

var _ sandboxsessionsport.Repository = (*Repository)(nil)

// Save — без id вставляет новую строку (уникальный индекс (task_id,user_id)
// не даст завести вторую активную сессию на ту же пару — вызывающая сторона
// сперва должна удалить старую через Delete).
func (r *Repository) Save(ctx context.Context, s *sandboxsessionsdomain.Session) (bool, error) {
	const query = `
		INSERT INTO core.sandbox_sessions (task_id, user_id, sandbox_id)
		VALUES ($1, $2, $3)
		ON CONFLICT (task_id, user_id) DO NOTHING
		RETURNING id, created_at`
	var id int64
	var createdAt time.Time
	err := r.pool.QueryRow(ctx, query, s.TaskID(), s.UserID(), s.SandboxID()).Scan(&id, &createdAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("создание сессии песочницы (task=%d, user=%d): %w", s.TaskID(), s.UserID(), err)
	}
	s.MarkPersisted(id, createdAt)
	return true, nil
}

func (r *Repository) FindByUserAndTask(ctx context.Context, userID, taskID int64) (*sandboxsessionsdomain.Session, error) {
	const query = `
		SELECT id, task_id, user_id, sandbox_id, created_at
		FROM core.sandbox_sessions
		WHERE user_id = $1 AND task_id = $2`

	var id, tid, uid int64
	var sandboxID string
	var createdAt time.Time
	err := r.pool.QueryRow(ctx, query, userID, taskID).Scan(&id, &tid, &uid, &sandboxID, &createdAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("поиск сессии песочницы (task=%d, user=%d): %w", taskID, userID, err)
	}
	return sandboxsessionsdomain.Hydrate(id, tid, uid, sandboxID, createdAt), nil
}

func (r *Repository) ListByUser(ctx context.Context, userID int64) ([]*sandboxsessionsdomain.Session, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, task_id, user_id, sandbox_id, created_at
		FROM core.sandbox_sessions
		WHERE user_id = $1`, userID)
	if err != nil {
		return nil, fmt.Errorf("список сессий песочниц (user=%d): %w", userID, err)
	}
	defer rows.Close()

	out := make([]*sandboxsessionsdomain.Session, 0, 1)
	for rows.Next() {
		var id, tid, uid int64
		var sandboxID string
		var createdAt time.Time
		if err := rows.Scan(&id, &tid, &uid, &sandboxID, &createdAt); err != nil {
			return nil, fmt.Errorf("чтение сессии песочницы (user=%d): %w", userID, err)
		}
		out = append(out, sandboxsessionsdomain.Hydrate(id, tid, uid, sandboxID, createdAt))
	}
	return out, rows.Err()
}

func (r *Repository) DeleteSession(ctx context.Context, userID, taskID int64, sandboxID string) error {
	_, err := r.pool.Exec(ctx, `DELETE FROM core.sandbox_sessions WHERE user_id = $1 AND task_id = $2 AND sandbox_id = $3`, userID, taskID, sandboxID)
	if err != nil {
		return fmt.Errorf("удаление сессии песочницы (task=%d, user=%d): %w", taskID, userID, err)
	}
	return nil
}
