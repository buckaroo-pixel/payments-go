package query_test

import (
	"context"
	"slices"
	"testing"

	groupspostgres "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/groups/adapters/out/postgres"
	groupsquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/groups/application/query"
	groupsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/groups/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db/dbtest"
)

// Студенты преподавателя — участники только его потоков (по курсу — только
// потоков этого курса); у чужого преподавателя и без потоков — пусто.
func TestTeacherStudentIDs(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	repo := groupspostgres.NewRepository(pool)
	tx := db.NewTransactor(pool)
	svc := groupsquery.NewService(repo, nil, nil, nil, nil, nil, nil)

	teacher, other, loner := dbtest.User(t, pool), dbtest.User(t, pool), dbtest.User(t, pool)
	courseA, courseB := dbtest.Course(t, pool), dbtest.Course(t, pool)
	mineA1, mineA2, mineB, foreign := dbtest.User(t, pool), dbtest.User(t, pool), dbtest.User(t, pool), dbtest.User(t, pool)

	mk := func(owner, course int64, members ...int64) {
		t.Helper()
		g, err := groupsdomain.NewGroup(dbtest.Unique("g"), "ВУЗ", "2026", course, owner)
		if err != nil {
			t.Fatal(err)
		}
		if err := tx.WithinTx(ctx, func(q db.Querier) error { return repo.Save(ctx, q, g) }); err != nil {
			t.Fatal(err)
		}
		for _, m := range members {
			if err := repo.AddMember(ctx, g.ID(), m); err != nil {
				t.Fatal(err)
			}
		}
	}
	mk(teacher, courseA, mineA1, mineA2)
	mk(teacher, courseB, mineB, mineA1) // mineA1 в двух потоках — без дублей
	mk(other, courseA, foreign)

	all, owns, err := svc.TeacherStudentIDs(ctx, teacher, nil)
	if err != nil || !owns || len(all) != 3 || !slices.Contains(all, mineA1) || !slices.Contains(all, mineB) || slices.Contains(all, foreign) {
		t.Fatalf("все потоки: %v owns=%v err=%v", all, owns, err)
	}
	onlyA, owns, err := svc.TeacherStudentIDs(ctx, teacher, &courseA)
	if err != nil || !owns || len(onlyA) != 2 || slices.Contains(onlyA, mineB) {
		t.Fatalf("курс A: %v owns=%v err=%v", onlyA, owns, err)
	}
	none, owns, err := svc.TeacherStudentIDs(ctx, loner, &courseA)
	if err != nil || owns || len(none) != 0 || none == nil {
		t.Fatalf("без потоков: %#v owns=%v err=%v", none, owns, err)
	}
}
