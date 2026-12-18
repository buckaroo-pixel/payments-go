package postgres_test

import (
	"context"
	"testing"

	enrollmentpostgres "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/enrollment/adapters/out/postgres"
	enrollmentdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/enrollment/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db/dbtest"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/scope"
)

// Ростер курса для преподавателя — только студенты из набора, total тоже;
// пустой набор не показывает никого.
func TestRosterRestrictedToStudents(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	repo := enrollmentpostgres.NewRepository(pool)
	tx := db.NewTransactor(pool)
	course := dbtest.Course(t, pool)
	mine, other := dbtest.User(t, pool), dbtest.User(t, pool)
	for _, uid := range []int64{mine, other} {
		e := enrollmentdomain.NewEnrollment(uid, course)
		if err := tx.WithinTx(ctx, func(q db.Querier) error { return repo.Save(ctx, q, e) }); err != nil {
			t.Fatal(err)
		}
	}

	check := func(name string, only scope.Filter, want int) {
		t.Helper()
		list, total, err := repo.ListByCourse(ctx, course, only, 20, 0)
		if err != nil {
			t.Fatal(err)
		}
		if len(list) != want || total != want {
			t.Errorf("%s: %d записей (total %d), ожидали %d", name, len(list), total, want)
		}
	}
	check("без ограничения", scope.Filter{}, 2)
	check("только свой", scope.Filter{Restrict: true, IDs: []int64{mine}}, 1)
	check("пустой набор", scope.Filter{Restrict: true}, 0)
}
