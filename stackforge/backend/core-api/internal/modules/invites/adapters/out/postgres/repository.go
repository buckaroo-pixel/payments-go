// Package postgres — реализация invitesport.Repository поверх Postgres.
package postgres

import (
	"context"
	"errors"
	"fmt"
	"github.com/google/uuid"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	invitesport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/invites/application/port"
	invitesdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/invites/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
)

type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

var _ invitesport.Repository = (*Repository)(nil)

// Save сохраняет агрегат целиком: без id — вставляет новую строку, иначе
// обновляет (после создания меняются только redeemed_at/redeemed_by — сам
// факт погашения приглашения). Токен генерирует БД (DEFAULT
// gen_random_uuid(), см. миграцию 000018), expires_at считает Go
// (NewInvite), поэтому вставляется явно, а не полагается на DEFAULT.
func (r *Repository) Save(ctx context.Context, q db.Querier, i *invitesdomain.Invite) error {
	if i.ID() == 0 {
		const query = `
			INSERT INTO core.course_invites (course_id, invited_by, email, expires_at, multi_use, max_uses)
			VALUES ($1, $2, $3, $4, $5, $6)
			RETURNING id, token, expires_at, created_at`
		var id int64
		var token string
		var expiresAt, createdAt = i.ExpiresAt(), i.CreatedAt()
		err := q.QueryRow(ctx, query, i.CourseID(), i.InvitedBy(), i.Email(), i.ExpiresAt(), i.MultiUse(), i.MaxUses()).
			Scan(&id, &token, &expiresAt, &createdAt)
		if err != nil {
			return fmt.Errorf("создание приглашения на курс %d: %w", i.CourseID(), err)
		}
		i.MarkPersisted(id, token, expiresAt, createdAt)
		return nil
	}

	const query = `
		UPDATE core.course_invites
		SET redeemed_at = $2, redeemed_by = $3
		WHERE id = $1 AND redeemed_at IS NULL`
	tag, err := q.Exec(ctx, query, i.ID(), i.RedeemedAt(), i.RedeemedBy())
	if err != nil {
		return fmt.Errorf("обновление приглашения %d: %w", i.ID(), err)
	}
	if tag.RowsAffected() == 0 {
		return invitesport.ErrInviteRedeemed
	}
	return nil
}

// inviteLockSpace — пространство advisory-блокировок именных приглашений.
const inviteLockSpace = 17018

func (r *Repository) FindReusableManual(ctx context.Context, q db.Querier, courseID int64, email string, since time.Time) (*invitesdomain.Invite, error) {
	if _, err := q.Exec(ctx, `SELECT pg_advisory_xact_lock($1, hashtext($2::bigint || ':' || lower($3)))`, inviteLockSpace, courseID, email); err != nil {
		return nil, fmt.Errorf("блокировка приглашений курса %d: %w", courseID, err)
	}
	rows, err := q.Query(ctx, `
		SELECT id, course_id, invited_by, email, token, expires_at, redeemed_at, redeemed_by, created_at, multi_use, max_uses, uses_count
		FROM core.course_invites
		WHERE course_id = $1 AND lower(email) = lower($2)
		  AND ((redeemed_at IS NULL AND expires_at > now()) OR created_at >= $3)
		ORDER BY id DESC
		LIMIT 1`, courseID, email, since)
	if err != nil {
		return nil, fmt.Errorf("поиск приглашения курса %d: %w", courseID, err)
	}
	list, err := scanRows(rows)
	if err != nil || len(list) == 0 {
		return nil, err
	}
	return list[0], nil
}

func (r *Repository) FindByToken(ctx context.Context, token string) (*invitesdomain.Invite, error) {
	// Токен хранится как UUID: строка другого вида — просто «не найдено»,
	// а не ошибка синтаксиса Postgres (была 500 на ссылке /invite/мусор).
	if _, err := uuid.Parse(token); err != nil {
		return nil, nil
	}
	const query = `
		SELECT id, course_id, invited_by, email, token, expires_at, redeemed_at, redeemed_by, created_at, multi_use, max_uses, uses_count
		FROM core.course_invites
		WHERE token = $1`
	i, err := r.scanOne(ctx, query, token)
	if err != nil {
		return nil, fmt.Errorf("поиск приглашения по токену: %w", err)
	}
	return i, nil
}

// FindByID — приглашение по id (гейт прав на отзыв); nil, если его нет.
func (r *Repository) FindByID(ctx context.Context, id int64) (*invitesdomain.Invite, error) {
	const query = `
		SELECT id, course_id, invited_by, email, token, expires_at, redeemed_at, redeemed_by, created_at, multi_use, max_uses, uses_count
		FROM core.course_invites
		WHERE id = $1`
	i, err := r.scanOne(ctx, query, id)
	if err != nil {
		return nil, fmt.Errorf("поиск приглашения %d: %w", id, err)
	}
	return i, nil
}

// FindPendingByEmail — неистраченные и ещё не просроченные приглашения на
// этот email, для автопогашения при регистрации (см.
// command.Service.RedeemPendingForEmail). Регистр email не важен —
// сравнение по lower(), тот же индекс, что и в миграции 000018.
func (r *Repository) FindPendingByEmail(ctx context.Context, email string) ([]*invitesdomain.Invite, error) {
	const query = `
		SELECT id, course_id, invited_by, email, token, expires_at, redeemed_at, redeemed_by, created_at, multi_use, max_uses, uses_count
		FROM core.course_invites
		WHERE lower(email) = lower($1) AND redeemed_at IS NULL AND expires_at > now()`
	return r.list(ctx, query, email)
}

func (r *Repository) ListByCourse(ctx context.Context, courseID int64, pendingOnly bool, limit int, cursor int64) ([]*invitesdomain.Invite, int, error) {
	const filter = `course_id = $1 AND (NOT $2 OR (redeemed_at IS NULL AND expires_at > now() AND (max_uses IS NULL OR uses_count < max_uses)))`
	var total int
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM core.course_invites WHERE `+filter, courseID, pendingOnly).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("подсчёт приглашений курса %d: %w", courseID, err)
	}
	const query = `
		SELECT id, course_id, invited_by, email, token, expires_at, redeemed_at, redeemed_by, created_at, multi_use, max_uses, uses_count
		FROM core.course_invites
		WHERE ` + filter + ` AND ($4::bigint = 0 OR id < $4)
		ORDER BY id DESC
		LIMIT $3`
	items, err := r.list(ctx, query, courseID, pendingOnly, limit, cursor)
	return items, total, err
}

// Delete отзывает ещё не погашенное приглашение. Удаление затронувшее 0
// строк неоднозначно само по себе (нет строки вовсе, или строка есть, но
// уже погашена) — различаем целевым SELECT, чтобы вызвавший application мог
// вернуть корректный apperr (NotFound vs Conflict).
func (r *Repository) Delete(ctx context.Context, id int64) error {
	const query = `DELETE FROM core.course_invites WHERE id = $1 AND redeemed_at IS NULL`
	tag, err := r.pool.Exec(ctx, query, id)
	if err != nil {
		return fmt.Errorf("отзыв приглашения %d: %w", id, err)
	}
	if tag.RowsAffected() > 0 {
		return nil
	}

	const existsQuery = `SELECT redeemed_at IS NOT NULL FROM core.course_invites WHERE id = $1`
	var redeemed bool
	err = r.pool.QueryRow(ctx, existsQuery, id).Scan(&redeemed)
	if errors.Is(err, pgx.ErrNoRows) {
		return invitesport.ErrInviteNotFound
	}
	if err != nil {
		return fmt.Errorf("проверка приглашения %d перед отзывом: %w", id, err)
	}
	if redeemed {
		return invitesport.ErrInviteRedeemed
	}
	// Строка существовала, не была погашена, но DELETE её не затронул —
	// значит её успели удалить конкурентно между DELETE и этим SELECT.
	return invitesport.ErrInviteNotFound
}

func (r *Repository) scanOne(ctx context.Context, query string, arg any) (*invitesdomain.Invite, error) {
	var id, courseID, invitedBy int64
	var email *string
	var token string
	var expiresAt, createdAt time.Time
	var redeemedAt *time.Time
	var redeemedBy *int64
	var multiUse bool
	var maxUses *int
	var usesCount int
	err := r.pool.QueryRow(ctx, query, arg).Scan(
		&id, &courseID, &invitedBy, &email, &token, &expiresAt, &redeemedAt, &redeemedBy, &createdAt, &multiUse, &maxUses, &usesCount,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	inv := invitesdomain.Hydrate(id, courseID, invitedBy, email, token, expiresAt, redeemedAt, redeemedBy, createdAt)
	inv.HydrateUsage(multiUse, maxUses, usesCount)
	return inv, nil
}

func (r *Repository) list(ctx context.Context, query string, args ...any) ([]*invitesdomain.Invite, error) {
	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("список приглашений: %w", err)
	}
	return scanRows(rows)
}

func scanRows(rows pgx.Rows) ([]*invitesdomain.Invite, error) {
	defer rows.Close()

	var list []*invitesdomain.Invite
	for rows.Next() {
		var id, courseID, invitedBy int64
		var email *string
		var token string
		var expiresAt, createdAt time.Time
		var redeemedAt *time.Time
		var redeemedBy *int64
		var multiUse bool
		var maxUses *int
		var usesCount int
		if err := rows.Scan(&id, &courseID, &invitedBy, &email, &token, &expiresAt, &redeemedAt, &redeemedBy, &createdAt, &multiUse, &maxUses, &usesCount); err != nil {
			return nil, fmt.Errorf("чтение приглашения: %w", err)
		}
		inv := invitesdomain.Hydrate(id, courseID, invitedBy, email, token, expiresAt, redeemedAt, redeemedBy, createdAt)
		inv.HydrateUsage(multiUse, maxUses, usesCount)
		list = append(list, inv)
	}
	return list, rows.Err()
}

func (r *Repository) RecordUse(ctx context.Context, q db.Querier, inviteID, userID int64) (bool, error) {
	tag, err := q.Exec(ctx, `INSERT INTO core.course_invite_uses (invite_id, user_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`, inviteID, userID)
	if err != nil {
		return false, fmt.Errorf("запись по ссылке %d: %w", inviteID, err)
	}
	if tag.RowsAffected() == 0 {
		return false, nil
	}
	// Строка приглашения блокируется на UPDATE: два одновременных входа по
	// последнему месту не проходят оба.
	tag, err = q.Exec(ctx, `UPDATE core.course_invites SET uses_count = uses_count + 1
		WHERE id = $1 AND (max_uses IS NULL OR uses_count < max_uses)`, inviteID)
	if err != nil {
		return false, fmt.Errorf("счётчик ссылки %d: %w", inviteID, err)
	}
	if tag.RowsAffected() == 0 {
		return false, invitesport.ErrInviteExhausted
	}
	return true, nil
}
