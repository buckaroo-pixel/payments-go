// Package query — операции comments, которые только читают: ветки
// обсуждения, собственные реакции, право видеть код чужих решений.
package query

import (
	"context"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"

	commentsport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/comments/application/port"
	commentsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/comments/domain"
)

type Service struct {
	repo        commentsport.Repository
	reactions   commentsport.ReactionsRepository
	tasks       commentsport.TaskReader
	submissions commentsport.SubmissionReader
	snapshots   commentsport.OrderSnapshots
}

func NewService(repo commentsport.Repository, reactions commentsport.ReactionsRepository, tasksReader commentsport.TaskReader, submissionsReader commentsport.SubmissionReader, snapshots commentsport.OrderSnapshots) *Service {
	return &Service{repo: repo, reactions: reactions, tasks: tasksReader, submissions: submissionsReader, snapshots: snapshots}
}

// ThreadPage — страница веток обсуждения. TotalCount — видимых веток во
// всём обсуждении, CommentCount — живых комментариев в нём же (корни без
// заглушек и ответы): счётчик «Дискуссия · N» верен и тогда, когда
// загружена только первая страница. NextCursor пуст — дальше веток нет.
type ThreadPage struct {
	Threads      []commentsdomain.Thread
	Limit        int
	NextCursor   string
	TotalCount   int
	CommentCount int
}

// ListThreads — страница веток обсуждения задачи в порядке order. Порядок
// считается по корням: из Postgres — корни с числом живых ответов, из Redis
// (один pipeline) — живые реакции только корней и только если порядок от
// них зависит (best/popular), а не отстающая колонка core.comments.like_count
// — иначе реакция не поднимала бы комментарий сразу. Ответы, их реакции и
// всё остальное — только для веток выданной страницы.
func (s *Service) ListThreads(ctx context.Context, taskID int64, order commentsdomain.ThreadSort, cursor string, limit int) (ThreadPage, error) {
	cur, hasCursor, err := commentsdomain.ParseThreadCursor(cursor, order)
	if err != nil {
		return ThreadPage{}, err
	}
	if _, err := s.tasks.Get(ctx, taskID); err != nil {
		return ThreadPage{}, err
	}
	all, err := s.repo.ListHeads(ctx, taskID)
	if err != nil {
		return ThreadPage{}, err
	}
	heads := commentsdomain.VisibleHeads(all)

	counted := map[int64]bool{}
	var (
		page []commentsdomain.ThreadHead
		next commentsdomain.ThreadCursor
		more bool
	)
	if !hasCursor {
		// Первая страница: порядок считается по живым реакциям и, если
		// страниц больше одной, запоминается снимком — следующие берутся
		// из него и не сдвигаются от реакций, пока человек листает.
		if order != commentsdomain.SortNew {
			if err := s.applyCounts(ctx, rootsOf(heads), counted); err != nil {
				return ThreadPage{}, err
			}
		}
		commentsdomain.SortHeads(heads, order)
		var nextOffset int
		page, nextOffset, more = commentsdomain.PageHeads(heads, 0, limit)
		if more {
			ids := make([]int64, len(heads))
			for i, h := range heads {
				ids[i] = h.Root.ID()
			}
			token, err := s.snapshots.Save(ctx, ids)
			if err != nil {
				return ThreadPage{}, err
			}
			next = commentsdomain.ThreadCursor{Order: order, Snapshot: token, Offset: nextOffset}
		}
	} else {
		ids, found, err := s.snapshots.Load(ctx, cur.Snapshot)
		if err != nil {
			return ThreadPage{}, err
		}
		if !found {
			return ThreadPage{}, apperr.Conflict("список обсуждения устарел — обновите его")
		}
		var nextOffset int
		page, nextOffset, more = commentsdomain.PageFromSnapshot(heads, ids, cur.Offset, limit)
		if more {
			next = commentsdomain.ThreadCursor{Order: order, Snapshot: cur.Snapshot, Offset: nextOffset}
		}
	}

	pageRoots := rootsOf(page)
	rootIDs := make([]int64, len(pageRoots))
	for i, c := range pageRoots {
		rootIDs[i] = c.ID()
	}
	replies, err := s.repo.ListReplies(ctx, rootIDs)
	if err != nil {
		return ThreadPage{}, err
	}
	if err := s.applyCounts(ctx, append(pageRoots, replies...), counted); err != nil {
		return ThreadPage{}, err
	}

	out := ThreadPage{
		Threads:      commentsdomain.AssembleThreads(page, replies),
		Limit:        limit,
		TotalCount:   len(heads),
		CommentCount: commentsdomain.CommentCount(heads),
	}
	if more {
		out.NextCursor = commentsdomain.EncodeThreadCursor(next)
	}
	return out, nil
}

func rootsOf(heads []commentsdomain.ThreadHead) []*commentsdomain.Comment {
	roots := make([]*commentsdomain.Comment, len(heads))
	for i, h := range heads {
		roots[i] = h.Root
	}
	return roots
}

// applyCounts — живые счётчики реакций из Redis одним pipeline для тех из
// list, у кого их ещё нет (done — уже проставленные).
func (s *Service) applyCounts(ctx context.Context, list []*commentsdomain.Comment, done map[int64]bool) error {
	ids := make([]int64, 0, len(list))
	for _, c := range list {
		if !done[c.ID()] {
			ids = append(ids, c.ID())
		}
	}
	if len(ids) == 0 {
		return nil
	}
	counts, err := s.reactions.CountsPipelined(ctx, ids)
	if err != nil {
		return err
	}
	for _, c := range list {
		if !done[c.ID()] {
			c.SetReactionCounts(counts[c.ID()])
			done[c.ID()] = true
		}
	}
	return nil
}

// MyReactions — собственные реакции userID на комментарии из commentIDs
// (id из уже полученного ListThreads — только Redis, без Postgres).
func (s *Service) MyReactions(ctx context.Context, commentIDs []int64, userID int64) (map[int64]commentsdomain.Reaction, error) {
	return s.reactions.MinePipelined(ctx, commentIDs, userID)
}

// CanSeeSolutions — код, приложенный к комментариям (чужие решения), видят
// только решившие задачу по-настоящему (зачтённая сдача, не пробный
// запуск) и преподаватели/админы — иначе обсуждение было бы спойлером.
func (s *Service) CanSeeSolutions(ctx context.Context, taskID, userID int64, staff bool) (bool, error) {
	if staff {
		return true, nil
	}
	return s.submissions.HasSolved(ctx, userID, taskID)
}
