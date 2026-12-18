// Package port — интерфейсы, которые нужны application-слою comments.
package port

import (
	"context"
	"time"

	commentsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/comments/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
)

// Repository — порт хранения агрегата Comment в Postgres.
type Repository interface {
	// Save — q должен быть транзакцией: повтор того же комментария (тот же
	// автор, задача, сабмит, родитель и текст) в коротком окне не
	// вставляется, c получает id уже сохранённого.
	Save(ctx context.Context, q db.Querier, c *commentsdomain.Comment) error
	FindByID(ctx context.Context, id int64) (*commentsdomain.Comment, error)
	// ListHeads — все корни задачи (включая удалённые — ради заглушек веток)
	// с числом живых ответов, в хронологическом порядке; видимые ветки,
	// порядок и страницу считает commentsdomain поверх живых реакций.
	ListHeads(ctx context.Context, taskID int64) ([]commentsdomain.ThreadHead, error)
	// ListReplies — живые ответы веток rootIDs (только страница выдачи, не
	// всё обсуждение).
	ListReplies(ctx context.Context, rootIDs []int64) ([]*commentsdomain.Comment, error)
	// SoftDelete — проставляет deleted_at и стирает текст; уже удалённый не
	// трогает (false).
	SoftDelete(ctx context.Context, id int64, at time.Time) (bool, error)
	UpdateLikeCount(ctx context.Context, q db.Querier, commentID int64, count int) error
}

// ReactionsRepository — порт живых реакций в Redis (см. application,
// FlushLikeCounts про то, почему число «нравится» не сразу в Postgres).
type ReactionsRepository interface {
	// Set — ставит реакцию пользователя (ReactionNone снимает любую);
	// «нравится» и «не нравится» взаимоисключающие, повтор той же реакции
	// ничего не меняет.
	Set(ctx context.Context, commentID, userID int64, r commentsdomain.Reaction) error
	LikeCount(ctx context.Context, commentID int64) (int, error)
	// CountsPipelined — «нравится» и «не нравится» сразу для всех
	// комментариев списка (порядок веток; наружу — только «нравится»).
	CountsPipelined(ctx context.Context, commentIDs []int64) (map[int64]commentsdomain.ReactionCounts, error)
	// MinePipelined — собственная реакция userID на каждый из commentIDs
	// (отсутствие ключа — реакции нет).
	MinePipelined(ctx context.Context, commentIDs []int64, userID int64) (map[int64]commentsdomain.Reaction, error)
	PopDirty(ctx context.Context, limit int64) ([]int64, error)
	Delete(ctx context.Context, commentID int64) error
}

// Task — то, что comments знает о задаче: достаточно факта существования.
type Task struct {
	ID int64
}

// TaskReader — узкий порт на задачи.
type TaskReader interface {
	Get(ctx context.Context, id int64) (*Task, error)
}

// Submission — то, что comments знает о сабмите: чей он, по какой задаче и
// зачтён ли (гейт «комментировать можно только решением»).
type Submission struct {
	TaskID int64
	UserID int64
	Passed bool
}

// SubmissionReader — узкий порт на сабмиты: сабмит, которым подкреплён
// комментарий, и решил ли пользователь задачу по-настоящему (зачтённая
// сдача не пробным запуском) — гейт «код чужих решений видят только
// решившие».
type SubmissionReader interface {
	Get(ctx context.Context, id int64) (*Submission, error)
	HasSolved(ctx context.Context, userID, taskID int64) (bool, error)
}

// OrderSnapshots — снимки порядка корневых веток обсуждения. Порядок
// «Лучших» и «Популярных» зависит от живых реакций, поэтому первая страница
// запоминает весь порядок, а следующие берутся из снимка: пока человек
// листает, ветки не сдвигаются — нет ни повторов, ни пропусков.
type OrderSnapshots interface {
	Save(ctx context.Context, ids []int64) (token string, err error)
	// Load — found=false: снимок истёк.
	Load(ctx context.Context, token string) (ids []int64, found bool, err error)
}
