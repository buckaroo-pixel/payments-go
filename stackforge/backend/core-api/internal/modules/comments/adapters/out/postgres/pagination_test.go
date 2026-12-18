package postgres

import (
	"context"
	"fmt"
	"testing"

	commentsport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/comments/application/port"
	commentsquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/comments/application/query"
	commentsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/comments/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db/dbtest"
)

// fakeReactions — реакции в памяти вместо Redis; asked — у каких
// комментариев спрашивали счётчики (страница не должна тянуть всё).
type fakeReactions struct {
	likes map[int64]int
	asked map[int64]bool
}

func (f *fakeReactions) Set(context.Context, int64, int64, commentsdomain.Reaction) error {
	return nil
}
func (f *fakeReactions) LikeCount(_ context.Context, id int64) (int, error) { return f.likes[id], nil }
func (f *fakeReactions) CountsPipelined(_ context.Context, ids []int64) (map[int64]commentsdomain.ReactionCounts, error) {
	out := make(map[int64]commentsdomain.ReactionCounts, len(ids))
	for _, id := range ids {
		f.asked[id] = true
		out[id] = commentsdomain.ReactionCounts{Likes: f.likes[id]}
	}
	return out, nil
}
func (f *fakeReactions) MinePipelined(context.Context, []int64, int64) (map[int64]commentsdomain.Reaction, error) {
	return map[int64]commentsdomain.Reaction{}, nil
}
func (f *fakeReactions) PopDirty(context.Context, int64) ([]int64, error) { return nil, nil }
func (f *fakeReactions) Delete(context.Context, int64) error              { return nil }

type fakeTasks struct{}

func (fakeTasks) Get(_ context.Context, id int64) (*commentsport.Task, error) {
	return &commentsport.Task{ID: id}, nil
}

// Страницы обсуждения на настоящей базе: ветки идут подряд без повторов и
// пропусков в порядке сортировки, у каждой ветки страницы — все её живые
// ответы, счётчики — по всему обсуждению, курсор последней страницы пуст.
// Реакции спрашиваются только у корней (для порядка) и у ответов выданной
// страницы; у «Новых» — только у выданной страницы.
func TestListThreadsPages(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	repo := NewRepository(pool)
	tx := db.NewTransactor(pool)
	taskID := dbtest.Task(t, pool)
	passed := func(userID int64) int64 {
		var id int64
		if err := pool.QueryRow(ctx, `INSERT INTO core.submissions (task_id, user_id, status, dry_run) VALUES ($1, $2, 'passed', false) RETURNING id`,
			taskID, userID).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	save := func(c *commentsdomain.Comment) *commentsdomain.Comment {
		if err := tx.WithinTx(ctx, func(q db.Querier) error { return repo.Save(ctx, q, c) }); err != nil {
			t.Fatal(err)
		}
		return c
	}

	// 25 веток; у корня i — i «нравится»; у каждого пятого — два ответа.
	reactions := &fakeReactions{likes: map[int64]int{}, asked: map[int64]bool{}}
	var roots []*commentsdomain.Comment
	replyIDs := map[int64]bool{}
	for i := 0; i < 25; i++ {
		uid := dbtest.User(t, pool)
		c, _ := commentsdomain.NewComment(taskID, uid, passed(uid), fmt.Sprintf("ветка %d", i))
		save(c)
		reactions.likes[c.ID()] = i
		roots = append(roots, c)
		if i%5 == 0 {
			for j := 0; j < 2; j++ {
				rid := dbtest.User(t, pool)
				r, _ := commentsdomain.NewReply(c, rid, passed(rid), fmt.Sprintf("ответ %d.%d", i, j))
				save(r)
				replyIDs[r.ID()] = true
			}
		}
	}

	snapshots := &memSnapshots{m: map[string][]int64{}}
	svc := commentsquery.NewService(repo, reactions, fakeTasks{}, nil, snapshots)
	var seen []int64
	cursor := ""
	for pageNo := 0; ; pageNo++ {
		reactions.asked = map[int64]bool{}
		p, err := svc.ListThreads(ctx, taskID, commentsdomain.SortBest, cursor, 10)
		if err != nil {
			t.Fatal(err)
		}
		if p.TotalCount != 25 || p.CommentCount != 35 || p.Limit != 10 {
			t.Fatalf("страница %d: веток %d, комментариев %d, лимит %d — ожидали 25, 35, 10", pageNo, p.TotalCount, p.CommentCount, p.Limit)
		}
		pageReplies := map[int64]bool{}
		for _, th := range p.Threads {
			seen = append(seen, th.Root.ID())
			if th.Replies == nil {
				t.Fatal("ответы ветки — nil, ожидали []")
			}
			if th.Root.LikeCount() != reactions.likes[th.Root.ID()] {
				t.Fatalf("у корня %d «нравится» %d, ожидали живые %d", th.Root.ID(), th.Root.LikeCount(), reactions.likes[th.Root.ID()])
			}
			for _, r := range th.Replies {
				pageReplies[r.ID()] = true
			}
		}
		for id := range replyIDs {
			if reactions.asked[id] && !pageReplies[id] {
				t.Fatalf("страница %d спросила реакции ответа %d чужой ветки", pageNo, id)
			}
		}
		if p.NextCursor == "" {
			if len(p.Threads) != 5 {
				t.Fatalf("последняя страница: %d веток, ожидали 5", len(p.Threads))
			}
			break
		}
		if len(p.Threads) != 10 {
			t.Fatalf("страница %d: %d веток, ожидали 10", pageNo, len(p.Threads))
		}
		cursor = p.NextCursor
		// Пока человек листает, реакции меняются: порядок переворачивается
		// целиком. Следующие страницы идут по снимку первой — без повторов
		// и пропусков.
		for _, c := range roots {
			reactions.likes[c.ID()] = 100 - reactions.likes[c.ID()]
		}
	}
	// «Лучшие»: больше «нравится» — выше, то есть корни в обратном порядке.
	for i, id := range seen {
		if want := roots[len(roots)-1-i].ID(); id != want {
			t.Fatalf("позиция %d: ветка %d, ожидали %d", i, id, want)
		}
	}

	// Ветка с ответами на первой странице «Новых» (корень 20) — все ответы
	// приходят целиком; реакции спрашиваются только у выданного.
	reactions.asked = map[int64]bool{}
	p, err := svc.ListThreads(ctx, taskID, commentsdomain.SortNew, "", 5)
	if err != nil {
		t.Fatal(err)
	}
	if p.Threads[4].Root.ID() != roots[20].ID() || len(p.Threads[4].Replies) != 2 {
		t.Fatalf("«Новые»: пятая ветка %d с %d ответами, ожидали %d с двумя", p.Threads[4].Root.ID(), len(p.Threads[4].Replies), roots[20].ID())
	}
	if len(reactions.asked) != 7 {
		t.Fatalf("«Новые» спросили реакции у %d комментариев, ожидали 7 (5 корней и 2 ответа страницы)", len(reactions.asked))
	}

	// Курсор другой сортировки не принимается.
	if _, err := svc.ListThreads(ctx, taskID, commentsdomain.SortPopular, p.NextCursor, 5); err == nil {
		t.Fatal("курсор «Новых» принят для «Популярных»")
	}
	// Смещение за концом снимка — пустая страница без курсора; истёкший
	// снимок — ошибка (клиент перечитывает первую страницу).
	token, _ := snapshots.Save(ctx, []int64{roots[0].ID()})
	far := commentsdomain.EncodeThreadCursor(commentsdomain.ThreadCursor{Order: commentsdomain.SortNew, Snapshot: token, Offset: 100})
	if p, err := svc.ListThreads(ctx, taskID, commentsdomain.SortNew, far, 5); err != nil || len(p.Threads) != 0 || p.Threads == nil || p.NextCursor != "" {
		t.Fatalf("за концом: %v, %v", p, err)
	}
	gone := commentsdomain.EncodeThreadCursor(commentsdomain.ThreadCursor{Order: commentsdomain.SortNew, Snapshot: "нет-такого", Offset: 5})
	if _, err := svc.ListThreads(ctx, taskID, commentsdomain.SortNew, gone, 5); err == nil {
		t.Fatal("курсор истёкшего снимка принят")
	}
}

// memSnapshots — снимки порядка в памяти (вместо Redis).
type memSnapshots struct {
	m map[string][]int64
	n int
}

func (s *memSnapshots) Save(_ context.Context, ids []int64) (string, error) {
	s.n++
	token := fmt.Sprintf("s%d", s.n)
	s.m[token] = append([]int64(nil), ids...)
	return token, nil
}

func (s *memSnapshots) Load(_ context.Context, token string) ([]int64, bool, error) {
	ids, ok := s.m[token]
	return ids, ok, nil
}
