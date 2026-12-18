// Package command — операции comments, которые мутируют состояние:
// Create/React/Delete, и обслуживающий FlushLikeCounts.
package command

import (
	"context"
	"log"
	"time"

	commentsport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/comments/application/port"
	commentsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/comments/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
)

// Service — зависит от узких портов на tasks (задача существует) и
// submissions (сабмит, на который ссылается комментарий, — собственный и
// зачтённый, см. Create).
type Service struct {
	repo        commentsport.Repository
	reactions   commentsport.ReactionsRepository
	tx          db.Transactor
	tasks       commentsport.TaskReader
	submissions commentsport.SubmissionReader
}

func NewService(repo commentsport.Repository, reactions commentsport.ReactionsRepository, tx db.Transactor, tasksReader commentsport.TaskReader, submissionsReader commentsport.SubmissionReader) *Service {
	return &Service{repo: repo, reactions: reactions, tx: tx, tasks: tasksReader, submissions: submissionsReader}
}

// Create — комментировать можно только собственным зачтённым сабмитом по
// этой же задаче: это одновременно гейт "только для решивших" и источник
// "как человек решил", который показывается вместе с текстом (см.
// adapters/in/http). Ответ (parentID) — то же правило; ответ на ответ
// крепится к корню ветки (см. commentsdomain.NewReply).
func (s *Service) Create(ctx context.Context, taskID, userID, submissionID int64, text string, parentID *int64) (*commentsdomain.Comment, error) {
	if _, err := s.tasks.Get(ctx, taskID); err != nil {
		return nil, err
	}

	sub, err := s.submissions.Get(ctx, submissionID)
	if err != nil {
		return nil, err
	}
	if sub.TaskID != taskID {
		return nil, apperr.Invalid("сабмит относится к другой задаче")
	}
	if sub.UserID != userID {
		return nil, apperr.Forbidden("нельзя комментировать чужим сабмитом")
	}
	if !sub.Passed {
		return nil, apperr.Invalid("комментировать можно только зачтённым решением")
	}

	var c *commentsdomain.Comment
	if parentID != nil {
		parent, err := s.repo.FindByID(ctx, *parentID)
		if err != nil {
			return nil, err
		}
		if parent == nil || parent.TaskID() != taskID {
			return nil, apperr.NotFound("комментарий, на который вы отвечаете, не найден")
		}
		c, err = commentsdomain.NewReply(parent, userID, submissionID, text)
		if err != nil {
			return nil, err
		}
	} else {
		c, err = commentsdomain.NewComment(taskID, userID, submissionID, text)
		if err != nil {
			return nil, err
		}
	}
	if err := s.tx.WithinTx(ctx, func(q db.Querier) error {
		return s.repo.Save(ctx, q, c)
	}); err != nil {
		return nil, err
	}
	return c, nil
}

// React — реакция пользователя на комментарий: SADD/SREM в Redis, не
// INSERT в Postgres (не дёргать БД на каждый клик). Идемпотентно: повтор
// той же реакции ничего не меняет; «нравится» и «не нравится»
// взаимоисключающие. Возвращает комментарий с живым числом «нравится».
func (s *Service) React(ctx context.Context, commentID, userID int64, r commentsdomain.Reaction) (*commentsdomain.Comment, error) {
	c, err := s.repo.FindByID(ctx, commentID)
	if err != nil {
		return nil, err
	}
	if c == nil || c.IsDeleted() {
		return nil, apperr.NotFound("комментарий не найден")
	}
	if err := s.reactions.Set(ctx, commentID, userID, r); err != nil {
		return nil, err
	}
	count, err := s.reactions.LikeCount(ctx, commentID)
	if err != nil {
		return nil, err
	}
	c.SetLikeCount(count)
	return c, nil
}

// FlushLikeCounts — переносит счётчики «нравится» из Redis в Postgres
// пачкой: один тик — один поход по изменившимся с прошлого раза
// комментариям, а не по одному UPDATE на каждый клик. Только для
// устойчивости колонки core.comments.like_count (SQL-отчётность, холодный
// Redis) — путь чтения "вживую" на неё не полагается.
func (s *Service) FlushLikeCounts(ctx context.Context) error {
	const batchLimit = 1000
	ids, err := s.reactions.PopDirty(ctx, batchLimit)
	if err != nil {
		return err
	}
	for _, id := range ids {
		count, err := s.reactions.LikeCount(ctx, id)
		if err != nil {
			return err
		}
		if err := s.tx.WithinTx(ctx, func(q db.Querier) error {
			return s.repo.UpdateLikeCount(ctx, q, id, count)
		}); err != nil {
			return err
		}
	}
	return nil
}

// StartLikeCountFlusher — фоновый тикер вокруг FlushLikeCounts (по образцу
// broker.StartRelay). Ошибка одного тика не должна ронять процесс —
// логируем и ждём следующего.
func (s *Service) StartLikeCountFlusher(ctx context.Context, interval time.Duration) <-chan struct{} {
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				// Остановка: последний сброс накопленного в Redis, иначе до 10 с
				// лайков не попали бы в Postgres (в Redis они не пропадут, но
				// счётчик в базе отстанет до следующего запуска).
				fctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
				if err := s.FlushLikeCounts(fctx); err != nil {
					log.Printf("финальный флаш счётчиков лайков: %v", err)
				}
				cancel()
				return
			case <-ticker.C:
				if err := s.FlushLikeCounts(ctx); err != nil {
					log.Printf("флаш счётчиков лайков: %v", err)
				}
			}
		}
	}()
	return finished
}

// Delete — удалить может автор или модератор (teacher/admin). Удаление
// мягкое (см. commentsdomain, VisibleHeads): ответы удалённого корня
// остаются. Повторное удаление — не ошибка.
func (s *Service) Delete(ctx context.Context, requesterID int64, requesterIsModerator bool, id int64) error {
	c, err := s.repo.FindByID(ctx, id)
	if err != nil {
		return err
	}
	if c == nil {
		return apperr.NotFound("комментарий не найден")
	}
	if c.UserID() != requesterID && !requesterIsModerator {
		return apperr.Forbidden("нет прав на удаление чужого комментария")
	}
	if c.IsDeleted() {
		return nil
	}
	c.MarkDeleted(time.Now())
	if _, err := s.repo.SoftDelete(ctx, id, *c.DeletedAt()); err != nil {
		return err
	}
	return s.reactions.Delete(ctx, id)
}
