// Package postgres — реализация crport.Repository.
package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	crport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/courserequests/application/port"
	crdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/courserequests/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
)

type Repository struct{ pool *pgxpool.Pool }

func NewRepository(pool *pgxpool.Pool) *Repository { return &Repository{pool: pool} }

var _ crport.Repository = (*Repository)(nil)

const cols = `id, group_id, course_id, author_id, body, state, claimed_by, created_at, updated_at`

func scan(row pgx.Row) (*crdomain.CourseRequest, error) {
	var id, groupID, courseID, authorID int64
	var body, state string
	var claimedBy *int64
	var createdAt, updatedAt time.Time
	if err := row.Scan(&id, &groupID, &courseID, &authorID, &body, &state, &claimedBy, &createdAt, &updatedAt); err != nil {
		return nil, err
	}
	return crdomain.Hydrate(id, groupID, courseID, authorID, body, crdomain.State(state), claimedBy, createdAt, updatedAt), nil
}

func (r *Repository) Save(ctx context.Context, q db.Querier, c *crdomain.CourseRequest) error {
	if c.ID() == 0 {
		const query = `INSERT INTO core.course_requests (group_id, course_id, author_id, body) VALUES ($1,$2,$3,$4) RETURNING id, created_at, updated_at`
		var id int64
		var created, updated time.Time
		if err := q.QueryRow(ctx, query, c.GroupID(), c.CourseID(), c.AuthorID(), c.Body()).Scan(&id, &created, &updated); err != nil {
			return fmt.Errorf("создание заявки на правку курса: %w", err)
		}
		c.MarkPersisted(id, created, updated)
		return nil
	}
	const query = `UPDATE core.course_requests SET state = $2, claimed_by = $3, updated_at = now() WHERE id = $1 AND state = $4`
	tag, err := q.Exec(ctx, query, c.ID(), string(c.State()), c.ClaimedBy(), string(c.PersistedState()))
	if err != nil {
		return fmt.Errorf("обновление заявки %d: %w", c.ID(), err)
	}
	if tag.RowsAffected() == 0 {
		return crport.ErrConcurrentChange
	}
	return nil
}

// courseRequestLockSpace — пространство advisory-блокировок заявок.
const courseRequestLockSpace = 17037

func (r *Repository) FindDuplicate(ctx context.Context, q db.Querier, c *crdomain.CourseRequest, since time.Time) (*crdomain.CourseRequest, error) {
	if _, err := q.Exec(ctx, `SELECT pg_advisory_xact_lock($1, hashtext($2::bigint || ':' || $3::bigint))`, courseRequestLockSpace, c.AuthorID(), c.GroupID()); err != nil {
		return nil, fmt.Errorf("блокировка заявок потока %d: %w", c.GroupID(), err)
	}
	dup, err := scan(q.QueryRow(ctx, `SELECT `+cols+` FROM core.course_requests
		WHERE author_id = $1 AND group_id = $2 AND body = $3 AND created_at >= $4
		ORDER BY id LIMIT 1`, c.AuthorID(), c.GroupID(), c.Body(), since))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return dup, err
}

func (r *Repository) FindByID(ctx context.Context, id int64) (*crdomain.CourseRequest, error) {
	c, err := scan(r.pool.QueryRow(ctx, `SELECT `+cols+` FROM core.course_requests WHERE id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return c, err
}

func (r *Repository) List(ctx context.Context, state crdomain.State, groupID int64, limit int, cursor int64) ([]*crdomain.CourseRequest, int, error) {
	const filter = `($1 = '' OR state = $1) AND ($2::bigint = 0 OR group_id = $2)`
	var total int
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM core.course_requests WHERE `+filter, string(state), groupID).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("подсчёт заявок на правку: %w", err)
	}
	rows, err := r.pool.Query(ctx, `SELECT `+cols+` FROM core.course_requests
		WHERE `+filter+` AND ($4::bigint = 0 OR id < $4)
		ORDER BY id DESC
		LIMIT $3`, string(state), groupID, limit, cursor)
	if err != nil {
		return nil, 0, fmt.Errorf("список заявок на правку: %w", err)
	}
	defer rows.Close()
	out := []*crdomain.CourseRequest{}
	for rows.Next() {
		c, err := scan(rows)
		if err != nil {
			return nil, 0, fmt.Errorf("чтение заявки: %w", err)
		}
		out = append(out, c)
	}
	return out, total, rows.Err()
}
