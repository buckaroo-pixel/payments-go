// Package postgres — реализация lessonsport.Repository поверх Postgres.
package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	lessonsport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/lessons/application/port"
	lessonsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/lessons/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
)

type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

var _ lessonsport.Repository = (*Repository)(nil)

func (r *Repository) Save(ctx context.Context, q db.Querier, l *lessonsdomain.Lesson) error {
	if l.ID() == 0 {
		const query = `
			INSERT INTO core.lessons (course_id, slug, title, theory, position, state, module_id)
			VALUES ($1, $2, $3, $4,
				-- Позиция 0 — «не задана»: урок встаёт в конец курса.
				CASE WHEN $5 = 0 THEN (SELECT COALESCE(max(position), 0) + 1 FROM core.lessons WHERE course_id = $1) ELSE $5 END,
				$6, $7)
			RETURNING id, position, created_at, updated_at`
		var id int64
		var position int
		var createdAt, updatedAt = l.CreatedAt(), l.UpdatedAt()
		err := q.QueryRow(ctx, query, l.CourseID(), l.Slug().String(), l.Title(), l.Theory(), l.Position(), string(l.State()), l.ModuleID()).
			Scan(&id, &position, &createdAt, &updatedAt)
		if err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" {
				return lessonsdomain.ErrSlugExists
			}
			return fmt.Errorf("создание урока %q: %w", l.Slug(), err)
		}
		l.MarkPersisted(id, createdAt, updatedAt)
		l.AssignPosition(position)
		return nil
	}

	const query = `
		UPDATE core.lessons
		SET title = $2, theory = $3, position = $4, state = $5, updated_at = now()
		WHERE id = $1
		RETURNING updated_at`
	var updatedAt = l.UpdatedAt()
	if err := q.QueryRow(ctx, query, l.ID(), l.Title(), l.Theory(), l.Position(), string(l.State())).Scan(&updatedAt); err != nil {
		return fmt.Errorf("обновление урока %d: %w", l.ID(), err)
	}
	l.MarkPersisted(l.ID(), l.CreatedAt(), updatedAt)
	return nil
}

func (r *Repository) FindByID(ctx context.Context, id int64) (*lessonsdomain.Lesson, error) {
	const query = `
		SELECT id, course_id, slug, title, theory, position, state, module_id, created_at, updated_at
		FROM core.lessons
		WHERE id = $1`
	return r.scan(r.pool.QueryRow(ctx, query, id))
}

func (r *Repository) ListByCourse(ctx context.Context, courseID int64) ([]*lessonsdomain.Lesson, error) {
	const query = `
		SELECT id, course_id, slug, title, theory, position, state, module_id, created_at, updated_at
		FROM core.lessons
		WHERE course_id = $1
		ORDER BY position, created_at`

	rows, err := r.pool.Query(ctx, query, courseID)
	if err != nil {
		return nil, fmt.Errorf("список уроков курса %d: %w", courseID, err)
	}
	defer rows.Close()

	var list []*lessonsdomain.Lesson
	for rows.Next() {
		l, err := r.scan(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, l)
	}
	return list, rows.Err()
}

// ListOutlinesByCourses — см. application/port.
func (r *Repository) ListOutlinesByCourses(ctx context.Context, courseIDs []int64) (map[int64][]lessonsdomain.Outline, error) {
	result := make(map[int64][]lessonsdomain.Outline, len(courseIDs))
	if len(courseIDs) == 0 {
		return result, nil
	}
	rows, err := r.pool.Query(ctx, `
		SELECT id, course_id, title, module_id
		FROM core.lessons
		WHERE course_id = ANY($1) AND state = 'published'
		ORDER BY course_id, position, created_at, id`, courseIDs)
	if err != nil {
		return nil, fmt.Errorf("оглавление курсов: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var o lessonsdomain.Outline
		if err := rows.Scan(&o.ID, &o.CourseID, &o.Title, &o.ModuleID); err != nil {
			return nil, fmt.Errorf("чтение строки оглавления: %w", err)
		}
		result[o.CourseID] = append(result[o.CourseID], o)
	}
	return result, rows.Err()
}

// Reorder — см. application/port. Строки курса берутся FOR UPDATE: два
// одновременных перестановки идут по очереди, второй увидит уже новый
// состав и свой порядок применит целиком поверх.
func (r *Repository) Reorder(ctx context.Context, q db.Querier, courseID int64, lessonIDs []int64) error {
	rows, err := q.Query(ctx, `SELECT id FROM core.lessons WHERE course_id = $1 ORDER BY id FOR UPDATE`, courseID)
	if err != nil {
		return fmt.Errorf("блокировка уроков курса %d: %w", courseID, err)
	}
	have := make(map[int64]struct{})
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return fmt.Errorf("чтение id урока: %w", err)
		}
		have[id] = struct{}{}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return fmt.Errorf("чтение уроков курса %d: %w", courseID, err)
	}
	if len(have) != len(lessonIDs) {
		return lessonsport.ErrOrderMismatch
	}
	for _, id := range lessonIDs {
		if _, ok := have[id]; !ok {
			return lessonsport.ErrOrderMismatch
		}
	}
	if _, err := q.Exec(ctx, `
		UPDATE core.lessons AS l
		SET position = o.ord
		FROM unnest($2::bigint[]) WITH ORDINALITY AS o(id, ord)
		WHERE l.id = o.id AND l.course_id = $1`, courseID, lessonIDs); err != nil {
		return fmt.Errorf("порядок уроков курса %d: %w", courseID, err)
	}
	return nil
}

func (r *Repository) Delete(ctx context.Context, id int64) (bool, error) {
	tag, err := r.pool.Exec(ctx, `DELETE FROM core.lessons WHERE id = $1`, id)
	if err != nil {
		return false, fmt.Errorf("удаление урока %d: %w", id, err)
	}
	return tag.RowsAffected() > 0, nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func (r *Repository) scan(row rowScanner) (*lessonsdomain.Lesson, error) {
	var id, courseID int64
	var slug, title, theory, state string
	var position int
	var moduleID *int64
	var createdAt, updatedAt time.Time
	err := row.Scan(&id, &courseID, &slug, &title, &theory, &position, &state, &moduleID, &createdAt, &updatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("чтение урока: %w", err)
	}
	return lessonsdomain.Hydrate(id, courseID, lessonsdomain.Slug(slug), title, theory, position, lessonsdomain.State(state), moduleID, createdAt, updatedAt), nil
}

// CountByCourses — число уроков каждого курса из набора; курса без уроков в
// карте нет. includeDrafts=false — только опубликованные.
func (r *Repository) CountByCourses(ctx context.Context, courseIDs []int64, includeDrafts bool) (map[int64]int, error) {
	result := make(map[int64]int, len(courseIDs))
	if len(courseIDs) == 0 {
		return result, nil
	}
	rows, err := r.pool.Query(ctx, `
		SELECT course_id, count(*) FROM core.lessons
		WHERE course_id = ANY($1) AND ($2 OR state = 'published')
		GROUP BY course_id`, courseIDs, includeDrafts)
	if err != nil {
		return nil, fmt.Errorf("подсчёт уроков курсов: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var courseID int64
		var n int
		if err := rows.Scan(&courseID, &n); err != nil {
			return nil, fmt.Errorf("чтение числа уроков курса: %w", err)
		}
		result[courseID] = n
	}
	return result, rows.Err()
}

// ListHiddenIDsByCourses — см. application/port.
func (r *Repository) ListHiddenIDsByCourses(ctx context.Context, courseIDs []int64) (map[int64][]int64, error) {
	result := make(map[int64][]int64)
	if len(courseIDs) == 0 {
		return result, nil
	}
	rows, err := r.pool.Query(ctx, `SELECT course_id, id FROM core.lessons WHERE course_id = ANY($1) AND state = 'draft' ORDER BY course_id, id`, courseIDs)
	if err != nil {
		return nil, fmt.Errorf("уроки-черновики курсов: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var courseID, id int64
		if err := rows.Scan(&courseID, &id); err != nil {
			return nil, fmt.Errorf("чтение урока-черновика: %w", err)
		}
		result[courseID] = append(result[courseID], id)
	}
	return result, rows.Err()
}

// ListAllHiddenIDs — см. application/port.
func (r *Repository) ListAllHiddenIDs(ctx context.Context) ([]int64, error) {
	rows, err := r.pool.Query(ctx, `SELECT id FROM core.lessons WHERE state = 'draft'`)
	if err != nil {
		return nil, fmt.Errorf("все уроки-черновики: %w", err)
	}
	defer rows.Close()
	ids := make([]int64, 0)
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("чтение урока-черновика: %w", err)
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// --- разделы курса ---

// SaveModule вставляет новый раздел (последним по position) или обновляет название.
func (r *Repository) SaveModule(ctx context.Context, q db.Querier, m *lessonsdomain.Module) error {
	var id int64
	var position int
	var createdAt, updatedAt time.Time
	if m.ID() == 0 {
		err := q.QueryRow(ctx, `
			INSERT INTO core.course_modules (course_id, title, position)
			VALUES ($1, $2, (SELECT COALESCE(max(position), 0) + 1 FROM core.course_modules WHERE course_id = $1))
			RETURNING id, position, created_at, updated_at`, m.CourseID(), m.Title()).Scan(&id, &position, &createdAt, &updatedAt)
		if err != nil {
			return fmt.Errorf("создание раздела %q: %w", m.Title(), err)
		}
		m.MarkPersisted(id, position, createdAt, updatedAt)
		return nil
	}
	err := q.QueryRow(ctx, `
		UPDATE core.course_modules SET title = $2, updated_at = now() WHERE id = $1
		RETURNING position, created_at, updated_at`, m.ID(), m.Title()).Scan(&position, &createdAt, &updatedAt)
	if err != nil {
		return fmt.Errorf("обновление раздела %d: %w", m.ID(), err)
	}
	m.MarkPersisted(m.ID(), position, createdAt, updatedAt)
	return nil
}

func (r *Repository) scanModule(row rowScanner) (*lessonsdomain.Module, error) {
	var id, courseID int64
	var title string
	var position int
	var createdAt, updatedAt time.Time
	if err := row.Scan(&id, &courseID, &title, &position, &createdAt, &updatedAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("чтение раздела: %w", err)
	}
	return lessonsdomain.HydrateModule(id, courseID, title, position, createdAt, updatedAt), nil
}

func (r *Repository) FindModule(ctx context.Context, id int64) (*lessonsdomain.Module, error) {
	return r.scanModule(r.pool.QueryRow(ctx, `
		SELECT id, course_id, title, position, created_at, updated_at FROM core.course_modules WHERE id = $1`, id))
}

func (r *Repository) ListModulesByCourse(ctx context.Context, courseID int64) ([]*lessonsdomain.Module, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, course_id, title, position, created_at, updated_at
		FROM core.course_modules WHERE course_id = $1 ORDER BY position, id`, courseID)
	if err != nil {
		return nil, fmt.Errorf("разделы курса %d: %w", courseID, err)
	}
	defer rows.Close()
	list := make([]*lessonsdomain.Module, 0)
	for rows.Next() {
		m, err := r.scanModule(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, m)
	}
	return list, rows.Err()
}

func (r *Repository) DeleteModule(ctx context.Context, id int64) (bool, error) {
	tag, err := r.pool.Exec(ctx, `DELETE FROM core.course_modules WHERE id = $1`, id)
	if err != nil {
		return false, fmt.Errorf("удаление раздела %d: %w", id, err)
	}
	return tag.RowsAffected() > 0, nil
}

// ApplyStructure — см. application/port. Блокируются строки уроков и разделов
// курса: две одновременные перестройки идут по очереди.
func (r *Repository) ApplyStructure(ctx context.Context, q db.Querier, courseID int64, placements []lessonsdomain.Placement, moduleOrder []int64) error {
	lessonIDs, err := lockedIDs(ctx, q, `SELECT id FROM core.lessons WHERE course_id = $1 ORDER BY id FOR UPDATE`, courseID)
	if err != nil {
		return fmt.Errorf("блокировка уроков курса %d: %w", courseID, err)
	}
	moduleIDs, err := lockedIDs(ctx, q, `SELECT id FROM core.course_modules WHERE course_id = $1 ORDER BY id FOR UPDATE`, courseID)
	if err != nil {
		return fmt.Errorf("блокировка разделов курса %d: %w", courseID, err)
	}
	if len(lessonIDs) != len(placements) || len(moduleIDs) != len(moduleOrder) {
		return lessonsport.ErrOrderMismatch
	}
	for _, id := range moduleOrder {
		if _, ok := moduleIDs[id]; !ok {
			return lessonsport.ErrOrderMismatch
		}
	}
	ids := make([]int64, len(placements))
	modules := make([]*int64, len(placements))
	for i, p := range placements {
		if _, ok := lessonIDs[p.LessonID]; !ok {
			return lessonsport.ErrOrderMismatch
		}
		if p.ModuleID != nil {
			if _, ok := moduleIDs[*p.ModuleID]; !ok {
				return lessonsport.ErrOrderMismatch
			}
		}
		ids[i], modules[i] = p.LessonID, p.ModuleID
	}
	if _, err := q.Exec(ctx, `
		UPDATE core.lessons AS l
		SET position = o.ord, module_id = o.module_id
		FROM unnest($2::bigint[], $3::bigint[]) WITH ORDINALITY AS o(id, module_id, ord)
		WHERE l.id = o.id AND l.course_id = $1`, courseID, ids, modules); err != nil {
		return fmt.Errorf("структура уроков курса %d: %w", courseID, err)
	}
	if len(moduleOrder) > 0 {
		if _, err := q.Exec(ctx, `
			UPDATE core.course_modules AS m
			SET position = o.ord
			FROM unnest($2::bigint[]) WITH ORDINALITY AS o(id, ord)
			WHERE m.id = o.id AND m.course_id = $1`, courseID, moduleOrder); err != nil {
			return fmt.Errorf("порядок разделов курса %d: %w", courseID, err)
		}
	}
	return nil
}

// lockedIDs читает id из запроса с FOR UPDATE во множество.
func lockedIDs(ctx context.Context, q db.Querier, query string, courseID int64) (map[int64]struct{}, error) {
	rows, err := q.Query(ctx, query, courseID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	set := make(map[int64]struct{})
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		set[id] = struct{}{}
	}
	return set, rows.Err()
}
