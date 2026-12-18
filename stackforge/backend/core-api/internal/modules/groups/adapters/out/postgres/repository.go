// Package postgres — реализация groupsport.Repository поверх Postgres.
package postgres

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	groupsport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/groups/application/port"
	groupsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/groups/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
)

type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

var _ groupsport.Repository = (*Repository)(nil)

func (r *Repository) Save(ctx context.Context, q db.Querier, g *groupsdomain.Group) error {
	if g.ID() == 0 {
		const query = `
			INSERT INTO core.groups (name, institution, term, course_id, owner_id)
			VALUES ($1, $2, $3, $4, $5)
			RETURNING id, created_at`
		var id int64
		var createdAt time.Time
		err := q.QueryRow(ctx, query, g.Name(), g.Institution(), g.Term(), g.CourseID(), g.OwnerID()).Scan(&id, &createdAt)
		if err != nil {
			return fmt.Errorf("создание потока %q: %w", g.Name(), err)
		}
		g.MarkPersisted(id, createdAt)
		return nil
	}

	const query = `UPDATE core.groups SET name = $2, institution = $3, term = $4, owner_id = $5 WHERE id = $1`
	if _, err := q.Exec(ctx, query, g.ID(), g.Name(), g.Institution(), g.Term(), g.OwnerID()); err != nil {
		return fmt.Errorf("обновление потока %d: %w", g.ID(), err)
	}
	return nil
}

// groupLockSpace — пространство advisory-блокировок создания потока.
const groupLockSpace = 17027

func (r *Repository) FindRecentDuplicate(ctx context.Context, q db.Querier, g *groupsdomain.Group, since time.Time) (*groupsdomain.Group, error) {
	if _, err := q.Exec(ctx, `SELECT pg_advisory_xact_lock($1, hashtext($2::bigint || ':' || $3::bigint))`, groupLockSpace, g.CourseID(), g.OwnerID()); err != nil {
		return nil, fmt.Errorf("блокировка создания потока: %w", err)
	}
	const query = `
		SELECT id, name, institution, term, course_id, owner_id, created_at FROM core.groups
		WHERE course_id = $1 AND owner_id = $2 AND name = $3 AND institution = $4 AND term = $5 AND created_at >= $6
		ORDER BY id LIMIT 1`
	return r.scanOne(q.QueryRow(ctx, query, g.CourseID(), g.OwnerID(), g.Name(), g.Institution(), g.Term(), since))
}

func (r *Repository) FindByID(ctx context.Context, id int64) (*groupsdomain.Group, error) {
	const query = `SELECT id, name, institution, term, course_id, owner_id, created_at FROM core.groups WHERE id = $1`
	return r.scanOne(r.pool.QueryRow(ctx, query, id))
}

func (r *Repository) Delete(ctx context.Context, id int64) (bool, error) {
	tag, err := r.pool.Exec(ctx, `DELETE FROM core.groups WHERE id = $1`, id)
	if err != nil {
		return false, fmt.Errorf("удаление потока %d: %w", id, err)
	}
	return tag.RowsAffected() > 0, nil
}

func (r *Repository) ListByOwner(ctx context.Context, ownerID int64) ([]*groupsdomain.Group, error) {
	const query = `
		SELECT id, name, institution, term, course_id, owner_id, created_at
		FROM core.groups WHERE owner_id = $1 ORDER BY id`
	return r.list(ctx, query, ownerID)
}

func (r *Repository) ListAll(ctx context.Context, institution string) ([]*groupsdomain.Group, error) {
	if institution == "" {
		const query = `SELECT id, name, institution, term, course_id, owner_id, created_at FROM core.groups ORDER BY id`
		return r.list(ctx, query)
	}
	const query = `
		SELECT id, name, institution, term, course_id, owner_id, created_at
		FROM core.groups WHERE institution = $1 ORDER BY id`
	return r.list(ctx, query, institution)
}

func (r *Repository) ListByOwnerPage(ctx context.Context, ownerID int64, f groupsport.ListFilter, limit int, cursor int64) ([]*groupsdomain.Group, int, error) {
	return r.page(ctx, "owner_id = $1", []any{ownerID}, f, limit, cursor)
}

func (r *Repository) ListAllPage(ctx context.Context, f groupsport.ListFilter, limit int, cursor int64) ([]*groupsdomain.Group, int, error) {
	return r.page(ctx, "TRUE", nil, f, limit, cursor)
}

// escapeLike экранирует служебные символы шаблона ILIKE.
func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

// page — страница потоков: базовое условие base (с параметрами baseArgs
// впереди) плюс необязательные фильтры f, затем строки после курсора в
// порядке заведения и общее число под фильтром.
func (r *Repository) page(ctx context.Context, base string, baseArgs []any, f groupsport.ListFilter, limit int, cursor int64) ([]*groupsdomain.Group, int, error) {
	where := []string{base}
	args := append([]any{}, baseArgs...)
	add := func(cond string, v any) {
		args = append(args, v)
		where = append(where, strings.ReplaceAll(cond, "?", "$"+strconv.Itoa(len(args))))
	}
	if f.Institution != "" {
		add("institution = ?", f.Institution)
	}
	if f.CourseID > 0 {
		add("course_id = ?", f.CourseID)
	}
	if q := strings.TrimSpace(f.Query); q != "" {
		add(`(name ILIKE ? ESCAPE '\' OR institution ILIKE ? ESCAPE '\')`, "%"+escapeLike(q)+"%")
	}
	filter := strings.Join(where, " AND ")

	var total int
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM core.groups WHERE `+filter, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("подсчёт потоков: %w", err)
	}
	args = append(args, cursor, limit)
	list, err := r.list(ctx, `
		SELECT id, name, institution, term, course_id, owner_id, created_at
		FROM core.groups WHERE `+filter+` AND id > $`+strconv.Itoa(len(args)-1)+`
		ORDER BY id
		LIMIT $`+strconv.Itoa(len(args)), args...)
	if err != nil {
		return nil, 0, err
	}
	return list, total, nil
}

func (r *Repository) AddMember(ctx context.Context, groupID, userID int64) error {
	const query = `
		INSERT INTO core.group_members (group_id, user_id)
		VALUES ($1, $2)
		ON CONFLICT (group_id, user_id) DO NOTHING`
	if _, err := r.pool.Exec(ctx, query, groupID, userID); err != nil {
		return fmt.Errorf("добавление студента %d в поток %d: %w", userID, groupID, err)
	}
	return nil
}

func (r *Repository) RemoveMember(ctx context.Context, groupID, userID int64) (bool, error) {
	tag, err := r.pool.Exec(ctx, `DELETE FROM core.group_members WHERE group_id = $1 AND user_id = $2`, groupID, userID)
	if err != nil {
		return false, fmt.Errorf("удаление студента %d из потока %d: %w", userID, groupID, err)
	}
	return tag.RowsAffected() > 0, nil
}

func (r *Repository) IsMember(ctx context.Context, groupID, userID int64) (bool, error) {
	const query = `SELECT EXISTS(SELECT 1 FROM core.group_members WHERE group_id = $1 AND user_id = $2)`
	var exists bool
	if err := r.pool.QueryRow(ctx, query, groupID, userID).Scan(&exists); err != nil {
		return false, fmt.Errorf("проверка членства студента %d в потоке %d: %w", userID, groupID, err)
	}
	return exists, nil
}

// noteDate — UTC-дата на момент вызова: и запись, и проверка лимита должны
// считать день одинаково, а не зависеть от TimeZone текущей сессии Postgres
// (см. package doc у note_date в миграции).
func noteDate() time.Time {
	return time.Now().UTC().Truncate(24 * time.Hour)
}

func (r *Repository) SaveTeacherNote(ctx context.Context, q db.Querier, n *groupsdomain.TeacherNote) error {
	const query = `
		INSERT INTO core.teacher_notes (teacher_id, student_id, body, note_date)
		VALUES ($1, $2, $3, $4)
		RETURNING id, created_at`
	var id int64
	var createdAt time.Time
	err := q.QueryRow(ctx, query, n.TeacherID(), n.StudentID(), n.Body(), noteDate()).Scan(&id, &createdAt)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return groupsport.ErrNoteAlreadySentToday
	}
	if err != nil {
		return fmt.Errorf("сохранение заметки студенту %d: %w", n.StudentID(), err)
	}
	n.MarkPersisted(id, createdAt)
	return nil
}

func (r *Repository) DeleteTeacherNote(ctx context.Context, id int64) error {
	if _, err := r.pool.Exec(ctx, `DELETE FROM core.teacher_notes WHERE id = $1`, id); err != nil {
		return fmt.Errorf("откат заметки %d: %w", id, err)
	}
	return nil
}

func (r *Repository) HasNoteToday(ctx context.Context, teacherID, studentID int64) (bool, error) {
	const query = `
		SELECT EXISTS(
			SELECT 1 FROM core.teacher_notes
			WHERE teacher_id = $1 AND student_id = $2 AND note_date = $3
		)`
	var exists bool
	if err := r.pool.QueryRow(ctx, query, teacherID, studentID, noteDate()).Scan(&exists); err != nil {
		return false, fmt.Errorf("проверка дневного лимита заметок (%d -> %d): %w", teacherID, studentID, err)
	}
	return exists, nil
}

func (r *Repository) ListMemberIDs(ctx context.Context, groupID int64) ([]int64, error) {
	rows, err := r.pool.Query(ctx, `SELECT user_id FROM core.group_members WHERE group_id = $1 ORDER BY added_at`, groupID)
	if err != nil {
		return nil, fmt.Errorf("список участников потока %d: %w", groupID, err)
	}
	defer rows.Close()

	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("чтение id участника: %w", err)
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// ListPeerUserIDs — все, с кем userID делит хотя бы один поток (включая
// самого userID) — одним запросом, без похода "мои потоки" → "участники
// каждого" (см. package doc в application/port). Источник фильтра "моя
// группа" в лидерборде.
func (r *Repository) ListPeerUserIDs(ctx context.Context, userID int64) ([]int64, error) {
	const query = `
		SELECT DISTINCT gm2.user_id
		FROM core.group_members gm1
		JOIN core.group_members gm2 ON gm2.group_id = gm1.group_id
		WHERE gm1.user_id = $1`
	rows, err := r.pool.Query(ctx, query, userID)
	if err != nil {
		return nil, fmt.Errorf("список сопотоковцев пользователя %d: %w", userID, err)
	}
	defer rows.Close()

	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("чтение id сопотоковца: %w", err)
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

type rowScanner interface {
	Scan(dest ...any) error
}

func (r *Repository) scanOne(row rowScanner) (*groupsdomain.Group, error) {
	var id, courseID, ownerID int64
	var name, institution, term string
	var createdAt time.Time
	err := row.Scan(&id, &name, &institution, &term, &courseID, &ownerID, &createdAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("чтение потока: %w", err)
	}
	return groupsdomain.Hydrate(id, name, institution, term, courseID, ownerID, createdAt), nil
}

func (r *Repository) list(ctx context.Context, query string, args ...any) ([]*groupsdomain.Group, error) {
	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("список потоков: %w", err)
	}
	defer rows.Close()

	var list []*groupsdomain.Group
	for rows.Next() {
		g, err := r.scanOne(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, g)
	}
	return list, rows.Err()
}
