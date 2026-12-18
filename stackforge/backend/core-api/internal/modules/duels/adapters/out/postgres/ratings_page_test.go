package postgres

import (
	"context"
	"testing"

	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db/dbtest"
)

// Лидерборд Эло одним запросом — тот же порядок, что у ListRatings
// (рейтинг↓, id↑), верх режется по limit, своя строка приходит с настоящим
// местом, total — все участники суженной лестницы; не сыгравший — без
// своей строки.
func TestRatingsPageMatchesListRatings(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	repo := NewRepository(pool)

	users := make([]int64, 5)
	for i := range users {
		users[i] = dbtest.User(t, pool)
	}
	ratings := []int{1100, 1250, 1100, 900} // users[4] не играл
	for i, r := range ratings {
		if _, err := pool.Exec(ctx, `INSERT INTO core.duel_ratings (user_id, rating) VALUES ($1,$2)`, users[i], r); err != nil {
			t.Fatal(err)
		}
	}

	full, err := repo.ListRatings(ctx, users)
	if err != nil {
		t.Fatal(err)
	}
	want := []int64{users[1], users[0], users[2], users[3]}
	for i := range want {
		if full[i].UserID != want[i] {
			t.Fatalf("ListRatings: порядок %+v", full)
		}
	}

	page, err := repo.RatingsPage(ctx, users, users[3], 2)
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 4 || len(page.Items) != 2 {
		t.Fatalf("total=%d, строк %d", page.Total, len(page.Items))
	}
	for i, it := range page.Items {
		if it.UserID != full[i].UserID || it.Rating != full[i].Rating || it.Place != i+1 {
			t.Errorf("место %d: %+v, ожидали %+v", i+1, it, full[i])
		}
	}
	if page.Me == nil || page.Me.UserID != users[3] || page.Me.Place != 4 || page.Me.Rating != 900 {
		t.Errorf("своя строка вне верха: %+v", page.Me)
	}

	inTop, err := repo.RatingsPage(ctx, users, users[0], 2)
	if err != nil {
		t.Fatal(err)
	}
	if inTop.Me == nil || inTop.Me.Place != 2 || len(inTop.Items) != 2 {
		t.Errorf("своя строка внутри верха: me=%+v, items=%+v", inTop.Me, inTop.Items)
	}

	none, err := repo.RatingsPage(ctx, users, users[4], 10)
	if err != nil {
		t.Fatal(err)
	}
	if none.Me != nil || none.Total != 4 || len(none.Items) != 4 {
		t.Errorf("не сыгравший: me=%+v, total=%d, строк %d", none.Me, none.Total, len(none.Items))
	}

	group, err := repo.RatingsPage(ctx, []int64{users[2], users[3]}, users[3], 10)
	if err != nil {
		t.Fatal(err)
	}
	if group.Total != 2 || group.Items[0].UserID != users[2] || group.Me == nil || group.Me.Place != 2 {
		t.Errorf("группа: %+v", group)
	}

	empty, err := repo.RatingsPage(ctx, []int64{}, users[0], 10)
	if err != nil {
		t.Fatal(err)
	}
	if empty.Items == nil || len(empty.Items) != 0 || empty.Total != 0 || empty.Me != nil {
		t.Errorf("пустой набор: %+v", empty)
	}
}
