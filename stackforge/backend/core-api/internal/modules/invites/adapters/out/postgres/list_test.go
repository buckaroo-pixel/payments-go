package postgres_test

import (
	"context"
	"testing"

	invitespostgres "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/invites/adapters/out/postgres"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db/dbtest"
)

// Страницы приглашений курса: свежие сверху, курсор продолжает без
// пропусков и повторов, total — по фильтру; pendingOnly отсекает погашенные
// и истёкшие.
func TestListByCoursePaginatesAndFiltersPending(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	courseID, otherCourse := dbtest.Course(t, pool), dbtest.Course(t, pool)
	teacher, student := dbtest.User(t, pool), dbtest.User(t, pool)

	insert := func(course int64, expires string, redeemed bool) int64 {
		t.Helper()
		var id int64
		err := pool.QueryRow(ctx, `
			INSERT INTO core.course_invites (course_id, invited_by, expires_at, redeemed_at, redeemed_by)
			VALUES ($1, $2, now() + $3::interval,
				CASE WHEN $4 THEN now() END, CASE WHEN $4 THEN $5::bigint END)
			RETURNING id`, course, teacher, expires, redeemed, student).Scan(&id)
		if err != nil {
			t.Fatalf("приглашение: %v", err)
		}
		return id
	}
	var pending []int64
	for range 3 {
		pending = append(pending, insert(courseID, "1 day", false))
	}
	insert(courseID, "-1 day", false) // истекло
	insert(courseID, "1 day", true)   // погашено
	insert(otherCourse, "1 day", false)

	repo := invitespostgres.NewRepository(pool)

	all, total, err := repo.ListByCourse(ctx, courseID, false, 100, 0)
	if err != nil {
		t.Fatal(err)
	}
	if total != 5 || len(all) != 5 {
		t.Fatalf("вся история: %d строк, total %d — ожидали 5 и 5", len(all), total)
	}

	first, total, err := repo.ListByCourse(ctx, courseID, true, 2, 0)
	if err != nil {
		t.Fatal(err)
	}
	if total != 3 || len(first) != 2 {
		t.Fatalf("ждущие, стр. 1: %d строк, total %d — ожидали 2 и 3", len(first), total)
	}
	if first[0].ID() != pending[2] || first[1].ID() != pending[1] {
		t.Fatalf("порядок стр. 1: %d, %d — ожидали свежие сверху %d, %d", first[0].ID(), first[1].ID(), pending[2], pending[1])
	}
	second, _, err := repo.ListByCourse(ctx, courseID, true, 2, first[1].ID())
	if err != nil {
		t.Fatal(err)
	}
	if len(second) != 1 || second[0].ID() != pending[0] {
		t.Fatalf("ждущие, стр. 2: %v — ожидали одно приглашение %d", len(second), pending[0])
	}
}
