package postgres

import (
	"context"
	"testing"

	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db/dbtest"
)

// Очередь ручной проверки: только manual_review и не пробные, только по
// заданным задачам и только от заданных пользователей (участников потока) —
// фильтр в SQL; старые первыми, курсор продолжает без пропусков и повторов,
// total и CountPendingReview считают тот же набор.
func TestListPendingReviewFiltersByMembersAndPaginates(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	r := NewRepository(pool)
	member, other, outsider := dbtest.User(t, pool), dbtest.User(t, pool), dbtest.User(t, pool)
	task, foreignTask := dbtest.Task(t, pool), dbtest.Task(t, pool)

	insert := func(task, user int64, status string, dry bool) int64 {
		var id int64
		if err := pool.QueryRow(ctx, `INSERT INTO core.submissions (task_id, user_id, status, dry_run) VALUES ($1,$2,$3,$4) RETURNING id`,
			task, user, status, dry).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	want := []int64{
		insert(task, member, "manual_review", false),
		insert(task, other, "manual_review", false),
		insert(task, member, "manual_review", false),
	}
	insert(task, outsider, "manual_review", false)      // не участник потока
	insert(foreignTask, member, "manual_review", false) // не задача курса
	insert(task, member, "manual_review", true)         // пробный
	insert(task, member, "passed", false)               // уже оценён

	tasks, users := []int64{task}, []int64{member, other}

	first, total, err := r.ListPendingReview(ctx, tasks, users, 2, 0)
	if err != nil {
		t.Fatal(err)
	}
	if total != 3 || len(first) != 2 || first[0].SubmissionID != want[0] || first[1].SubmissionID != want[1] {
		t.Fatalf("стр. 1: total %d, %+v — ожидали 3 и %v в порядке очереди", total, first, want[:2])
	}
	second, _, err := r.ListPendingReview(ctx, tasks, users, 2, first[1].SubmissionID)
	if err != nil {
		t.Fatal(err)
	}
	if len(second) != 1 || second[0].SubmissionID != want[2] {
		t.Fatalf("стр. 2: %+v — ожидали один сабмит %d", second, want[2])
	}

	n, err := r.CountPendingReview(ctx, tasks, users)
	if err != nil || n != 3 {
		t.Fatalf("CountPendingReview = %d, %v — ожидали 3", n, err)
	}

	empty, total, err := r.ListPendingReview(ctx, tasks, nil, 20, 0)
	if err != nil || empty == nil || len(empty) != 0 || total != 0 {
		t.Fatalf("поток без участников: %v, total %d, %v — ожидали пустой срез, не nil", empty, total, err)
	}
}
