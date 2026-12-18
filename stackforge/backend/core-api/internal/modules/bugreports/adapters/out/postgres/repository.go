// Package postgres — хранение баг-репортов в core.bug_reports.
package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	bugreportsport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/bugreports/application/port"
	bugreportsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/bugreports/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
)

// bugReportLockSpace — пространство advisory-блокировок репортов по автору.
const bugReportLockSpace = 17076

type Repository struct {
	pool *pgxpool.Pool
	tx   db.Transactor
}

func NewRepository(pool *pgxpool.Pool, tx db.Transactor) *Repository {
	return &Repository{pool: pool, tx: tx}
}

var _ bugreportsport.Repository = (*Repository)(nil)

func (r *Repository) SaveNew(ctx context.Context, b *bugreportsdomain.BugReport, since time.Time) (*bugreportsdomain.BugReport, error) {
	var out *bugreportsdomain.BugReport
	err := r.tx.WithinTx(ctx, func(q db.Querier) error {
		if _, err := q.Exec(ctx, `SELECT pg_advisory_xact_lock($1, $2::int)`, bugReportLockSpace, int32(b.UserID())); err != nil {
			return fmt.Errorf("блокировка баг-репортов автора: %w", err)
		}
		var dupID int64
		var created, updated time.Time
		err := q.QueryRow(ctx, `SELECT id, created_at, updated_at FROM core.bug_reports
			WHERE user_id = $1 AND body = $2 AND created_at >= $3 ORDER BY id LIMIT 1`,
			b.UserID(), b.Body(), since).Scan(&dupID, &created, &updated)
		switch {
		case err == nil:
			b.MarkPersisted(dupID, created, updated)
			out = b
			return nil
		case !errors.Is(err, pgx.ErrNoRows):
			return fmt.Errorf("поиск дубля баг-репорта: %w", err)
		}
		var id int64
		if err := q.QueryRow(ctx, `
			INSERT INTO core.bug_reports (user_id, body, page_path, user_agent, state)
			VALUES ($1, $2, $3, $4, $5) RETURNING id, created_at, updated_at`,
			b.UserID(), b.Body(), b.PagePath(), b.UserAgent(), b.State()).Scan(&id, &created, &updated); err != nil {
			return fmt.Errorf("сохранение баг-репорта: %w", err)
		}
		b.MarkPersisted(id, created, updated)
		out = b
		return nil
	})
	return out, err
}

const columns = `b.id, coalesce(b.user_id, 0), b.body, b.page_path, b.user_agent, b.state, b.created_at, b.updated_at`

func (r *Repository) FindByID(ctx context.Context, id int64) (*bugreportsdomain.BugReport, error) {
	var (
		uid                   int64
		body, page, ua, state string
		createdAt, updatedAt  time.Time
		rid                   int64
	)
	err := r.pool.QueryRow(ctx, `SELECT `+columns+` FROM core.bug_reports b WHERE b.id = $1`, id).
		Scan(&rid, &uid, &body, &page, &ua, &state, &createdAt, &updatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("баг-репорт %d: %w", id, err)
	}
	return bugreportsdomain.Hydrate(rid, uid, body, page, ua, state, createdAt, updatedAt), nil
}

func (r *Repository) SaveState(ctx context.Context, b *bugreportsdomain.BugReport) error {
	if _, err := r.pool.Exec(ctx, `UPDATE core.bug_reports SET state = $2, updated_at = now() WHERE id = $1`, b.ID(), b.State()); err != nil {
		return fmt.Errorf("статус баг-репорта %d: %w", b.ID(), err)
	}
	return nil
}

func (r *Repository) List(ctx context.Context, state string, limit int, cursor int64) ([]bugreportsdomain.Item, int, error) {
	var total int
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM core.bug_reports WHERE ($1 = '' OR state = $1)`, state).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("подсчёт баг-репортов: %w", err)
	}
	rows, err := r.pool.Query(ctx, `
		SELECT `+columns+`, coalesce(u.nickname, ''), coalesce(u.email, '')
		FROM core.bug_reports b LEFT JOIN core.users u ON u.id = b.user_id
		WHERE ($1 = '' OR b.state = $1) AND ($3::bigint = 0 OR b.id < $3)
		ORDER BY b.id DESC LIMIT $2`, state, limit, cursor)
	if err != nil {
		return nil, 0, fmt.Errorf("список баг-репортов: %w", err)
	}
	defer rows.Close()
	items := make([]bugreportsdomain.Item, 0)
	for rows.Next() {
		var id, uid int64
		var body, page, ua, st, nick, email string
		var createdAt, updatedAt time.Time
		if err := rows.Scan(&id, &uid, &body, &page, &ua, &st, &createdAt, &updatedAt, &nick, &email); err != nil {
			return nil, 0, fmt.Errorf("чтение баг-репорта: %w", err)
		}
		items = append(items, bugreportsdomain.Item{
			Report: bugreportsdomain.Hydrate(id, uid, body, page, ua, st, createdAt, updatedAt), Nickname: nick, Email: email,
		})
	}
	return items, total, rows.Err()
}
