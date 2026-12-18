package postgres_test

import (
	"context"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	taskspostgres "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/tasks/adapters/out/postgres"
	tasksdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/tasks/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db/dbtest"
)

// Оценка задачи — итоговое состояние: повтор (и одновременный повтор) не
// плодит строк, «нравится» и «не нравится» взаимоисключающие, снятие —
// null; наружу считается только «нравится».
func TestTaskReactionIsIdempotentAndExclusive(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	repo := taskspostgres.NewRepository(pool)
	taskID := dbtest.Task(t, pool)
	alice, bob := dbtest.User(t, pool), dbtest.User(t, pool)

	var wg sync.WaitGroup
	for range 3 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := repo.SetReaction(ctx, taskID, alice, tasksdomain.ReactionLike); err != nil {
				t.Errorf("SetReaction: %v", err)
			}
		}()
	}
	wg.Wait()
	if err := repo.SetReaction(ctx, taskID, bob, tasksdomain.ReactionDislike); err != nil {
		t.Fatal(err)
	}

	sum, err := repo.ReactionSummary(ctx, taskID, alice)
	if err != nil {
		t.Fatal(err)
	}
	if sum.LikeCount != 1 || sum.Mine != tasksdomain.ReactionLike {
		t.Fatalf("после тройного «нравится» и одного «не нравится»: %+v, ожидали 1 и like", sum)
	}
	var rows int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM core.task_reactions WHERE task_id = $1`, taskID).Scan(&rows); err != nil || rows != 2 {
		t.Fatalf("строк оценок %d (%v), ожидали 2", rows, err)
	}

	if err := repo.SetReaction(ctx, taskID, alice, tasksdomain.ReactionDislike); err != nil {
		t.Fatal(err)
	}
	sum, _ = repo.ReactionSummary(ctx, taskID, alice)
	if sum.LikeCount != 0 || sum.Mine != tasksdomain.ReactionDislike {
		t.Fatalf("смена оценки на «не нравится»: %+v", sum)
	}

	if err := repo.SetReaction(ctx, taskID, alice, tasksdomain.ReactionNone); err != nil {
		t.Fatal(err)
	}
	sum, _ = repo.ReactionSummary(ctx, taskID, alice)
	if sum.Mine != tasksdomain.ReactionNone {
		t.Fatalf("снятая оценка должна быть пустой: %+v", sum)
	}
}

func newTierTask(t *testing.T, pool *pgxpool.Pool, typ string, kyu int, verified bool, courseID *int64) int64 {
	t.Helper()
	ctx := context.Background()
	var id int64
	lang := any(71)
	checkMode, checker := any(nil), any(nil)
	if typ == "ssh_sandbox" {
		lang, checkMode, checker = nil, "auto", "true"
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO core.tasks (course_id, type, slug, title, difficulty, language_id, check_mode, checker_script, kyu_tier, verified_at)
		VALUES ($1, $2, $3, 'похожая', 'easy', $4, $5, $6, $7, CASE WHEN $8 THEN now() END) RETURNING id`,
		courseID, typ, dbtest.Unique("similar"), lang, checkMode, checker, kyu, verified).Scan(&id); err != nil {
		t.Fatalf("создание задачи: %v", err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM core.tasks WHERE id = $1`, id) })
	return id
}

func setTags(t *testing.T, pool *pgxpool.Pool, repo *taskspostgres.Repository, taskID int64, tags ...string) {
	t.Helper()
	if err := repo.SetTaskTags(context.Background(), pool, taskID, tags); err != nil {
		t.Fatalf("теги: %v", err)
	}
}

// Похожие: та же ветка, видимые зрителю, без самой задачи; общий тег важнее
// близости тира; далёкая по тиру без общих тегов не попадает.
func TestSimilarTasks(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	repo := taskspostgres.NewRepository(pool)
	tag := dbtest.Unique("tag")

	base := newTierTask(t, pool, "code_judge", 6, true, nil)
	setTags(t, pool, repo, base, tag)

	sharedTagFar := newTierTask(t, pool, "code_judge", 1, true, nil) // общий тег, тир далеко
	setTags(t, pool, repo, sharedTagFar, tag)
	nearTier := newTierTask(t, pool, "code_judge", 7, true, nil) // без общих тегов, тир рядом
	farNoTag := newTierTask(t, pool, "code_judge", 10, true, nil)
	unverified := newTierTask(t, pool, "code_judge", 6, false, nil)
	setTags(t, pool, repo, unverified, tag)
	otherBranch := newTierTask(t, pool, "ssh_sandbox", 6, true, nil)
	setTags(t, pool, repo, otherBranch, tag)
	draftCourse := dbtest.Course(t, pool)
	inDraft := newTierTask(t, pool, "code_judge", 6, true, &draftCourse)
	setTags(t, pool, repo, inDraft, tag)

	list, err := repo.Similar(ctx, base, true, []int64{draftCourse}, tasksdomain.SimilarTierWindow, 100)
	if err != nil {
		t.Fatal(err)
	}
	pos := map[int64]int{}
	for i, task := range list {
		pos[task.ID()] = i + 1
	}
	for _, id := range []int64{base, farNoTag, unverified, otherBranch, inDraft} {
		if pos[id] != 0 {
			t.Errorf("задача %d не должна попадать в похожие (позиция %d)", id, pos[id])
		}
	}
	if pos[sharedTagFar] == 0 || pos[nearTier] == 0 || pos[sharedTagFar] > pos[nearTier] {
		t.Fatalf("общий тег должен идти раньше близкого тира: общий тег=%d, тир рядом=%d", pos[sharedTagFar], pos[nearTier])
	}

	staffView, err := repo.Similar(ctx, base, false, nil, tasksdomain.SimilarTierWindow, 100)
	if err != nil {
		t.Fatal(err)
	}
	found := map[int64]bool{}
	for _, task := range staffView {
		found[task.ID()] = true
	}
	if !found[unverified] || !found[inDraft] {
		t.Fatal("staff видит и непроверенные задачи, и задачи черновиков")
	}
}
