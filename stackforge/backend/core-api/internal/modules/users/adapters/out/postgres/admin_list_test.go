package postgres

import (
	"context"
	"fmt"
	"testing"
	"time"

	usersport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/users/application/port"
	usersdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/users/domain"
)

// Список админа: поиск по подстроке (в том числе по имени), фильтр
// «заблокированные», порядок и общее число независимо от размера страницы;
// состояние блокировки переживает чтение агрегата.
func TestListAdminSearchStatusAndBlock(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	r := NewRepository(pool)
	tag := time.Now().UnixNano() % 1_000_000_000
	domain := fmt.Sprintf("@adm%d.test", tag)
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM core.users WHERE email LIKE $1`, "%"+domain) })

	mk := func(local string) *usersdomain.User {
		u, err := usersdomain.NewUser(local+domain, "x", usersdomain.RoleStudent, fmt.Sprintf("%s_%d", local, tag))
		if err != nil {
			t.Fatal(err)
		}
		if err := r.Save(ctx, pool, u); err != nil {
			t.Fatal(err)
		}
		return u
	}
	a, b, c := mk("alpha"), mk("beta"), mk("gamma")

	got, total, err := r.ListAdmin(ctx, usersport.AdminFilter{Q: domain, Limit: 2, Sort: usersport.SortNickname})
	if err != nil {
		t.Fatal(err)
	}
	if total != 3 || len(got) != 2 || got[0].User.ID() != a.ID() || got[1].User.ID() != b.ID() {
		t.Fatalf("страница 1: total=%d len=%d", total, len(got))
	}
	got, _, _ = r.ListAdmin(ctx, usersport.AdminFilter{Q: domain, Limit: 2, Offset: 2, Sort: usersport.SortNickname})
	if len(got) != 1 || got[0].User.ID() != c.ID() {
		t.Fatalf("страница 2: %d", len(got))
	}

	now := time.Now()
	if err := r.SetBlocked(ctx, pool, b.ID(), &now, "спам"); err != nil {
		t.Fatal(err)
	}
	got, total, err = r.ListAdmin(ctx, usersport.AdminFilter{Q: domain, Status: usersport.StatusBlocked, Limit: 10})
	if err != nil || total != 1 || len(got) != 1 || got[0].User.ID() != b.ID() || got[0].User.BlockedReason() != "спам" {
		t.Fatalf("заблокированные: total=%d err=%v", total, err)
	}
	loaded, err := r.FindByID(ctx, b.ID())
	if err != nil || loaded == nil || !loaded.Blocked() {
		t.Fatalf("FindByID теряет блокировку: %v %v", loaded, err)
	}
}
