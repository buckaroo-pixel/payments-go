// Package postgres — хранение заявок на демо в core.demo_requests.
package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	demorequestsport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/demorequests/application/port"
	demorequestsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/demorequests/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
)

type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

var _ demorequestsport.Repository = (*Repository)(nil)

func (r *Repository) ClaimCRMSend(ctx context.Context, id int64, staleBefore time.Time) (bool, error) {
	tag, err := r.pool.Exec(ctx, `
		UPDATE core.demo_requests SET crm_sending_at = now()
		WHERE id = $1 AND crm_deal_id IS NULL AND (crm_sending_at IS NULL OR crm_sending_at < $2)`, id, staleBefore)
	if err != nil {
		return false, fmt.Errorf("аренда отправки заявки %d в CRM: %w", id, err)
	}
	return tag.RowsAffected() == 1, nil
}

// demoRequestLockSpace — пространство advisory-блокировок заявок по email.
const demoRequestLockSpace = 17043

func (r *Repository) FindDuplicate(ctx context.Context, q db.Querier, d *demorequestsdomain.DemoRequest, since time.Time) (*demorequestsdomain.DemoRequest, error) {
	if _, err := q.Exec(ctx, `SELECT pg_advisory_xact_lock($1, hashtext(lower($2)))`, demoRequestLockSpace, d.Email()); err != nil {
		return nil, fmt.Errorf("блокировка заявок по email: %w", err)
	}
	rows, err := q.Query(ctx, `SELECT `+columns+` FROM core.demo_requests
		WHERE lower(email) = lower($1) AND created_at >= $2
		  AND institution = $3 AND contact_name = $4 AND phone = $5 AND comment = $6
		ORDER BY id LIMIT 1`, d.Email(), since, d.Institution(), d.ContactName(), d.Phone(), d.Comment())
	if err != nil {
		return nil, fmt.Errorf("поиск дубля заявки: %w", err)
	}
	list, err := scan(rows)
	if err != nil || len(list) == 0 {
		return nil, err
	}
	return list[0], nil
}

const columns = `id, institution, contact_name, email, phone, comment, state, created_at, updated_at,
	coalesce(crm_deal_id, ''), coalesce(crm_contact_id, ''), crm_synced_at, crm_error`

func (r *Repository) Save(ctx context.Context, q db.Querier, d *demorequestsdomain.DemoRequest) error {
	if d.ID() == 0 {
		var id int64
		var createdAt, updatedAt time.Time
		err := q.QueryRow(ctx, `
			INSERT INTO core.demo_requests (institution, contact_name, email, phone, comment, state)
			VALUES ($1, $2, $3, $4, $5, $6)
			RETURNING id, created_at, updated_at`,
			d.Institution(), d.ContactName(), d.Email(), d.Phone(), d.Comment(), d.State()).Scan(&id, &createdAt, &updatedAt)
		if err != nil {
			return fmt.Errorf("сохранение заявки на демо: %w", err)
		}
		d.MarkPersisted(id, createdAt, updatedAt)
		return nil
	}
	var updatedAt time.Time
	if err := q.QueryRow(ctx, `UPDATE core.demo_requests SET state = $2, updated_at = now() WHERE id = $1 RETURNING updated_at`,
		d.ID(), d.State()).Scan(&updatedAt); err != nil {
		return fmt.Errorf("обновление заявки на демо %d: %w", d.ID(), err)
	}
	d.MarkPersisted(d.ID(), d.CreatedAt(), updatedAt)
	return nil
}

func (r *Repository) SaveCRM(ctx context.Context, d *demorequestsdomain.DemoRequest) error {
	var dealID, contactID *string
	if d.CRMDealID() != "" {
		v, c := d.CRMDealID(), d.CRMContactID()
		dealID, contactID = &v, &c
	}
	if _, err := r.pool.Exec(ctx, `
		UPDATE core.demo_requests
		SET crm_deal_id = $2, crm_contact_id = $3, crm_synced_at = $4, crm_error = $5, crm_sending_at = NULL
		WHERE id = $1`, d.ID(), dealID, contactID, d.CRMSyncedAt(), d.CRMError()); err != nil {
		return fmt.Errorf("состояние CRM заявки %d: %w", d.ID(), err)
	}
	return nil
}

func (r *Repository) FindByID(ctx context.Context, id int64) (*demorequestsdomain.DemoRequest, error) {
	rows, err := r.pool.Query(ctx, `SELECT `+columns+` FROM core.demo_requests WHERE id = $1`, id)
	if err != nil {
		return nil, fmt.Errorf("заявка на демо %d: %w", id, err)
	}
	list, err := scan(rows)
	if err != nil || len(list) == 0 {
		return nil, err
	}
	return list[0], nil
}

func (r *Repository) List(ctx context.Context, state string, limit int, cursor int64) ([]*demorequestsdomain.DemoRequest, int, error) {
	var total int
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM core.demo_requests WHERE ($1 = '' OR state = $1)`, state).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("подсчёт заявок на демо: %w", err)
	}
	rows, err := r.pool.Query(ctx, `
		SELECT `+columns+` FROM core.demo_requests
		WHERE ($1 = '' OR state = $1) AND ($3::bigint = 0 OR id < $3)
		ORDER BY id DESC
		LIMIT $2`, state, limit, cursor)
	if err != nil {
		return nil, 0, fmt.Errorf("список заявок на демо: %w", err)
	}
	list, err := scan(rows)
	return list, total, err
}

func scan(rows pgx.Rows) ([]*demorequestsdomain.DemoRequest, error) {
	defer rows.Close()
	list := make([]*demorequestsdomain.DemoRequest, 0)
	for rows.Next() {
		var id int64
		var institution, name, email, phone, comment, state string
		var createdAt, updatedAt time.Time
		var dealID, contactID, crmError string
		var syncedAt *time.Time
		if err := rows.Scan(&id, &institution, &name, &email, &phone, &comment, &state, &createdAt, &updatedAt,
			&dealID, &contactID, &syncedAt, &crmError); err != nil {
			return nil, fmt.Errorf("чтение заявки на демо: %w", err)
		}
		d := demorequestsdomain.Hydrate(id, institution, name, email, phone, comment, state, createdAt, updatedAt)
		d.HydrateCRM(dealID, contactID, syncedAt, crmError)
		list = append(list, d)
	}
	if err := rows.Err(); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("чтение заявок на демо: %w", err)
	}
	return list, nil
}
