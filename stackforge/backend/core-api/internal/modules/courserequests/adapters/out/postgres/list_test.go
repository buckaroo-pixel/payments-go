package postgres_test

import (
	"context"
	"testing"

	crpostgres "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/courserequests/adapters/out/postgres"
	crdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/courserequests/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db/dbtest"
)

// Страницы заявок потока: свежие сверху, курсор продолжает без пропусков
// и повторов, total и фильтр state — по потоку; заявки другого потока не
// попадают. Общий список (groupID 0) видит заявки обоих потоков.
func TestListPaginatesByGroupAndState(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	owner := dbtest.User(t, pool)
	courseID := dbtest.Course(t, pool)
	group := func() int64 {
		var id int64
		if err := pool.QueryRow(ctx, `INSERT INTO core.groups (name, institution, term, course_id, owner_id) VALUES ('Поток', 'ВУЗ', '2026', $1, $2) RETURNING id`,
			courseID, owner).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	groupID, otherGroup := group(), group()
	insert := func(g int64, state string) int64 {
		var id int64
		if err := pool.QueryRow(ctx, `INSERT INTO core.course_requests (group_id, course_id, author_id, body, state) VALUES ($1, $2, $3, 'текст', $4) RETURNING id`,
			g, courseID, owner, state).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	var newIDs []int64
	for range 3 {
		newIDs = append(newIDs, insert(groupID, "new"))
	}
	closedID := insert(groupID, "closed")
	otherID := insert(otherGroup, "new")

	repo := crpostgres.NewRepository(pool)

	first, total, err := repo.List(ctx, "", groupID, 3, 0)
	if err != nil {
		t.Fatal(err)
	}
	if total != 4 || len(first) != 3 || first[0].ID() != closedID || first[2].ID() != newIDs[1] {
		t.Fatalf("стр. 1: %d строк, total %d, первая %d — ожидали 3, 4, свежую %d", len(first), total, first[0].ID(), closedID)
	}
	second, _, err := repo.List(ctx, "", groupID, 3, first[2].ID())
	if err != nil {
		t.Fatal(err)
	}
	if len(second) != 1 || second[0].ID() != newIDs[0] {
		t.Fatalf("стр. 2: %d строк — ожидали одну заявку %d", len(second), newIDs[0])
	}

	onlyNew, total, err := repo.List(ctx, crdomain.StateNew, groupID, 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if total != 3 || len(onlyNew) != 3 {
		t.Fatalf("state=new: %d строк, total %d — ожидали 3 и 3", len(onlyNew), total)
	}

	all, _, err := repo.List(ctx, crdomain.StateNew, 0, 100, otherID+1)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[int64]bool{}
	for _, r := range all {
		seen[r.ID()] = true
	}
	if !seen[otherID] || !seen[newIDs[2]] {
		t.Fatalf("общий список не видит заявки обоих потоков: %v", seen)
	}
}
