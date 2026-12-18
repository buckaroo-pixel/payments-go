// Package postgres — реализация commentsport.Repository поверх Postgres.
package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	commentsport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/comments/application/port"
	commentsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/comments/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
)

type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

var _ commentsport.Repository = (*Repository)(nil)

// commentLockSpace — пространство advisory-блокировок комментариев.
const commentLockSpace = 17016

// repeatWindow — тот же текст к той же задаче тем же сабмитом в ту же ветку
// в этом окне — повтор отправки (двойной клик, повтор после обрыва), а не
// новый комментарий.
const repeatWindow = time.Minute

const columns = `id, task_id, user_id, submission_id, parent_id, reply_to_user_id, text, like_count, deleted_at, created_at`

// Save — комментарии не редактируются, только создаются (и удаляются
// мягко, см. SoftDelete), поэтому только INSERT. like_count здесь не
// участвует — счёт «нравится» живёт в Redis (см. adapters/out/redis), в эту
// колонку периодически сбрасывается пачкой (см. application/command,
// FlushLikeCounts). q должен быть транзакцией: под блокировкой (автор,
// задача) повтор того же комментария в пределах repeatWindow не
// вставляется — c получает id и время уже сохранённого.
func (r *Repository) Save(ctx context.Context, q db.Querier, c *commentsdomain.Comment) error {
	if _, err := q.Exec(ctx, `SELECT pg_advisory_xact_lock($1, hashtext($2::bigint || ':' || $3::bigint))`, commentLockSpace, c.UserID(), c.TaskID()); err != nil {
		return fmt.Errorf("блокировка комментариев: %w", err)
	}
	var id int64
	var createdAt time.Time
	err := q.QueryRow(ctx, `
		SELECT id, created_at FROM core.comments
		WHERE user_id = $1 AND task_id = $2 AND submission_id = $3 AND text = $4
		  AND parent_id IS NOT DISTINCT FROM $5 AND deleted_at IS NULL
		  AND created_at > now() - make_interval(secs => $6)
		ORDER BY id DESC LIMIT 1`, c.UserID(), c.TaskID(), c.SubmissionID(), c.Text(), c.ParentID(), repeatWindow.Seconds()).Scan(&id, &createdAt)
	if err == nil {
		c.MarkPersisted(id, createdAt)
		return nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("поиск повторного комментария: %w", err)
	}

	const query = `
		INSERT INTO core.comments (task_id, user_id, submission_id, parent_id, reply_to_user_id, text)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id, created_at`
	if err := q.QueryRow(ctx, query, c.TaskID(), c.UserID(), c.SubmissionID(), c.ParentID(), c.ReplyToUserID(), c.Text()).Scan(&id, &createdAt); err != nil {
		return fmt.Errorf("создание комментария: %w", err)
	}
	c.MarkPersisted(id, createdAt)
	return nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scan(row rowScanner) (*commentsdomain.Comment, error) {
	var id, taskID, userID, submissionID int64
	var parentID, replyTo *int64
	var text string
	var likeCount int
	var deletedAt *time.Time
	var createdAt time.Time
	if err := row.Scan(&id, &taskID, &userID, &submissionID, &parentID, &replyTo, &text, &likeCount, &deletedAt, &createdAt); err != nil {
		return nil, err
	}
	return commentsdomain.Hydrate(id, taskID, userID, submissionID, parentID, replyTo, text, likeCount, deletedAt, createdAt), nil
}

func (r *Repository) FindByID(ctx context.Context, id int64) (*commentsdomain.Comment, error) {
	c, err := scan(r.pool.QueryRow(ctx, `SELECT `+columns+` FROM core.comments WHERE id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("чтение комментария %d: %w", id, err)
	}
	return c, nil
}

// ListHeads — корни задачи (и удалённые — ради заглушек веток) с числом
// живых ответов, в хронологическом порядке. Сами ответы здесь не читаются:
// их подгружает ListReplies только для веток выданной страницы. Видимость
// веток и окончательный порядок — commentsdomain.VisibleHeads/SortHeads
// поверх живых счётчиков из Redis.
func (r *Repository) ListHeads(ctx context.Context, taskID int64) ([]commentsdomain.ThreadHead, error) {
	const query = `
		SELECT c.id, c.task_id, c.user_id, c.submission_id, c.parent_id, c.reply_to_user_id, c.text, c.like_count, c.deleted_at, c.created_at,
		       COALESCE(r.n, 0)
		FROM core.comments c
		LEFT JOIN (
			SELECT parent_id, count(*) AS n FROM core.comments
			WHERE task_id = $1 AND parent_id IS NOT NULL AND deleted_at IS NULL
			GROUP BY parent_id
		) r ON r.parent_id = c.id
		WHERE c.task_id = $1 AND c.parent_id IS NULL
		ORDER BY c.created_at ASC, c.id ASC`
	rows, err := r.pool.Query(ctx, query, taskID)
	if err != nil {
		return nil, fmt.Errorf("ветки обсуждения задачи %d: %w", taskID, err)
	}
	defer rows.Close()

	heads := make([]commentsdomain.ThreadHead, 0)
	for rows.Next() {
		var id, tID, userID, submissionID int64
		var parentID, replyTo *int64
		var text string
		var likeCount, replies int
		var deletedAt *time.Time
		var createdAt time.Time
		if err := rows.Scan(&id, &tID, &userID, &submissionID, &parentID, &replyTo, &text, &likeCount, &deletedAt, &createdAt, &replies); err != nil {
			return nil, fmt.Errorf("чтение корня ветки: %w", err)
		}
		root := commentsdomain.Hydrate(id, tID, userID, submissionID, parentID, replyTo, text, likeCount, deletedAt, createdAt)
		heads = append(heads, commentsdomain.ThreadHead{Root: root, ReplyCount: replies})
	}
	return heads, rows.Err()
}

// ListReplies — живые ответы веток rootIDs по времени (индекс
// comments_parent_id_idx).
func (r *Repository) ListReplies(ctx context.Context, rootIDs []int64) ([]*commentsdomain.Comment, error) {
	list := make([]*commentsdomain.Comment, 0)
	if len(rootIDs) == 0 {
		return list, nil
	}
	rows, err := r.pool.Query(ctx, `SELECT `+columns+` FROM core.comments
		WHERE parent_id = ANY($1) AND deleted_at IS NULL
		ORDER BY created_at ASC, id ASC`, rootIDs)
	if err != nil {
		return nil, fmt.Errorf("ответы веток обсуждения: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		c, err := scan(rows)
		if err != nil {
			return nil, fmt.Errorf("чтение ответа: %w", err)
		}
		list = append(list, c)
	}
	return list, rows.Err()
}

// SoftDelete — условный UPDATE: удалённый второй раз не трогается.
func (r *Repository) SoftDelete(ctx context.Context, id int64, at time.Time) (bool, error) {
	tag, err := r.pool.Exec(ctx, `UPDATE core.comments SET deleted_at = $2, text = '', like_count = 0 WHERE id = $1 AND deleted_at IS NULL`, id, at)
	if err != nil {
		return false, fmt.Errorf("удаление комментария %d: %w", id, err)
	}
	return tag.RowsAffected() > 0, nil
}

// UpdateLikeCount — точечный UPDATE колонки-зеркала, вызывается только из
// периодического флаша (см. application/command, FlushLikeCounts), не с
// каждого клика.
func (r *Repository) UpdateLikeCount(ctx context.Context, q db.Querier, commentID int64, count int) error {
	const query = `UPDATE core.comments SET like_count = $2 WHERE id = $1`
	if _, err := q.Exec(ctx, query, commentID, count); err != nil {
		return fmt.Errorf("сохранение счётчика лайков комментария %d: %w", commentID, err)
	}
	return nil
}
