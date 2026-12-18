package postgres

import (
	"context"
	"testing"
	"time"

	commentsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/comments/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db/dbtest"
)

// Ответы сохраняются с корнем и адресатом; повтор того же текста в другую
// ветку — новый комментарий, в ту же — тот же; мягкое удаление стирает
// текст, повторное удаление ничего не трогает, удалённый остаётся в
// списке задачи (ради заглушки ветки).
func TestRepliesAndSoftDelete(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	repo := NewRepository(pool)
	tx := db.NewTransactor(pool)
	authorID, replierID, taskID := dbtest.User(t, pool), dbtest.User(t, pool), dbtest.Task(t, pool)
	passed := func(userID int64) int64 {
		var id int64
		if err := pool.QueryRow(ctx, `INSERT INTO core.submissions (task_id, user_id, status, dry_run) VALUES ($1, $2, 'passed', false) RETURNING id`,
			taskID, userID).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	authorSub, replierSub := passed(authorID), passed(replierID)
	save := func(c *commentsdomain.Comment) *commentsdomain.Comment {
		if err := tx.WithinTx(ctx, func(q db.Querier) error { return repo.Save(ctx, q, c) }); err != nil {
			t.Fatal(err)
		}
		return c
	}

	root, err := commentsdomain.NewComment(taskID, authorID, authorSub, "корень")
	if err != nil {
		t.Fatal(err)
	}
	save(root)
	other, _ := commentsdomain.NewComment(taskID, authorID, authorSub, "спасибо")
	save(other)

	reply, _ := commentsdomain.NewReply(root, replierID, replierSub, "спасибо")
	save(reply)
	repeat, _ := commentsdomain.NewReply(root, replierID, replierSub, "спасибо")
	save(repeat)
	if repeat.ID() != reply.ID() {
		t.Fatalf("повтор ответа в ту же ветку должен вернуть тот же комментарий: %d != %d", repeat.ID(), reply.ID())
	}

	got, err := repo.FindByID(ctx, reply.ID())
	if err != nil {
		t.Fatal(err)
	}
	if got.ParentID() == nil || *got.ParentID() != root.ID() || got.ReplyToUserID() == nil || *got.ReplyToUserID() != authorID {
		t.Fatalf("ответ должен помнить корень %d и адресата %d: %v %v", root.ID(), authorID, got.ParentID(), got.ReplyToUserID())
	}

	if ok, err := repo.SoftDelete(ctx, root.ID(), time.Now()); err != nil || !ok {
		t.Fatalf("первое удаление: %v, %v", ok, err)
	}
	if ok, err := repo.SoftDelete(ctx, root.ID(), time.Now()); err != nil || ok {
		t.Fatalf("повторное удаление не должно ничего менять: %v, %v", ok, err)
	}
	deleted, err := repo.FindByID(ctx, root.ID())
	if err != nil {
		t.Fatal(err)
	}
	if !deleted.IsDeleted() || deleted.Text() != "" {
		t.Fatalf("удалённый комментарий: deleted=%v text=%q", deleted.IsDeleted(), deleted.Text())
	}

	heads, err := repo.ListHeads(ctx, taskID)
	if err != nil {
		t.Fatal(err)
	}
	if len(heads) != 2 {
		t.Fatalf("корней задачи %d, ожидали 2 (удалённый корень и второй корень)", len(heads))
	}
	if heads[0].Root.ID() != root.ID() || heads[0].ReplyCount != 1 || heads[1].ReplyCount != 0 {
		t.Fatalf("корни %d/%d с ответами %d/%d, ожидали %d с одним ответом и второй без",
			heads[0].Root.ID(), heads[1].Root.ID(), heads[0].ReplyCount, heads[1].ReplyCount, root.ID())
	}
	if visible := commentsdomain.VisibleHeads(heads); len(visible) != 2 {
		t.Fatalf("веток %d, ожидали 2: удалённый корень с ответом остаётся заглушкой", len(visible))
	}
	replies, err := repo.ListReplies(ctx, []int64{root.ID(), other.ID()})
	if err != nil {
		t.Fatal(err)
	}
	if len(replies) != 1 || replies[0].ID() != reply.ID() {
		t.Fatalf("ответы веток: %v, ожидали только %d", replies, reply.ID())
	}

	// Удалённый ответ не считается и не читается: корень без живых ответов
	// исчезает из видимых веток.
	if _, err := repo.SoftDelete(ctx, reply.ID(), time.Now()); err != nil {
		t.Fatal(err)
	}
	heads, err = repo.ListHeads(ctx, taskID)
	if err != nil {
		t.Fatal(err)
	}
	if heads[0].ReplyCount != 0 {
		t.Fatalf("удалённый ответ посчитан: %d", heads[0].ReplyCount)
	}
	if visible := commentsdomain.VisibleHeads(heads); len(visible) != 1 || visible[0].Root.ID() != other.ID() {
		t.Fatalf("видимые ветки после удаления ответа: %d", len(visible))
	}
	if replies, err = repo.ListReplies(ctx, []int64{root.ID()}); err != nil || len(replies) != 0 {
		t.Fatalf("удалённый ответ прочитан: %v, %v", replies, err)
	}
	if replies, err = repo.ListReplies(ctx, nil); err != nil || replies == nil || len(replies) != 0 {
		t.Fatalf("ответы без веток: %v, %v", replies, err)
	}
}
