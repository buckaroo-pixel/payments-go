package postgres

import (
	"context"
	"strings"
	"testing"

	groupsport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/groups/application/port"
	groupsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/groups/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db/dbtest"
)

// Страницы потоков: в порядке заведения, курсор продолжает без пропусков и
// повторов; total — по фильтру (владелец или вуз), чужие потоки не
// попадают.
func TestListPagesByOwnerAndInstitution(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	repo := NewRepository(pool)
	courseID := dbtest.Course(t, pool)
	owner, otherOwner := dbtest.User(t, pool), dbtest.User(t, pool)
	institution := dbtest.Unique("вуз")

	create := func(ownerID int64, inst string) int64 {
		g, err := groupsdomain.NewGroup("Поток", inst, "2026", courseID, ownerID)
		if err != nil {
			t.Fatal(err)
		}
		if err := repo.Save(ctx, pool, g); err != nil {
			t.Fatal(err)
		}
		return g.ID()
	}
	mine := []int64{create(owner, institution), create(owner, institution), create(owner, "другой вуз")}
	foreign := create(otherOwner, institution)

	first, total, err := repo.ListByOwnerPage(ctx, owner, groupsport.ListFilter{}, 2, 0)
	if err != nil {
		t.Fatal(err)
	}
	if total != 3 || len(first) != 2 || first[0].ID() != mine[0] || first[1].ID() != mine[1] {
		t.Fatalf("владелец, стр. 1: total %d, %d строк — ожидали 3 и %v", total, len(first), mine[:2])
	}
	second, _, err := repo.ListByOwnerPage(ctx, owner, groupsport.ListFilter{}, 2, first[1].ID())
	if err != nil {
		t.Fatal(err)
	}
	if len(second) != 1 || second[0].ID() != mine[2] {
		t.Fatalf("владелец, стр. 2: %d строк — ожидали поток %d", len(second), mine[2])
	}

	byInst, total, err := repo.ListAllPage(ctx, groupsport.ListFilter{Institution: institution}, 20, 0)
	if err != nil {
		t.Fatal(err)
	}
	if total != 3 || len(byInst) != 3 || byInst[2].ID() != foreign {
		t.Fatalf("по вузу: total %d, %d строк — ожидали 3 потока вуза, последним %d", total, len(byInst), foreign)
	}

	all, total, err := repo.ListAllPage(ctx, groupsport.ListFilter{}, 1, mine[0]-1)
	if err != nil {
		t.Fatal(err)
	}
	if total < 4 || len(all) != 1 || all[0].ID() != mine[0] {
		t.Fatalf("все потоки: total %d, %d строк — ожидали продолжение с %d", total, len(all), mine[0])
	}

	// Поиск по подстроке (регистр и «%» не работают как шаблон) и по курсу.
	byQuery, total, err := repo.ListAllPage(ctx, groupsport.ListFilter{Query: strings.ToUpper(institution[:6]) + "%"}, 20, 0)
	if err != nil {
		t.Fatal(err)
	}
	if total != 0 || len(byQuery) != 0 {
		t.Fatalf("«%%» в поиске должен быть обычным символом: total %d", total)
	}
	byQuery, total, err = repo.ListByOwnerPage(ctx, owner, groupsport.ListFilter{Query: strings.ToUpper(institution), CourseID: courseID}, 20, 0)
	if err != nil {
		t.Fatal(err)
	}
	if total != 2 || len(byQuery) != 2 || byQuery[0].ID() != mine[0] {
		t.Fatalf("поиск+курс: total %d, %d строк — ожидали 2 потока владельца", total, len(byQuery))
	}
}
