package postgres

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	usersport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/users/application/port"
	usersdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/users/domain"
)

func testPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = "postgres://stackforge:stackforge@localhost:5432/stackforge?sslmode=disable"
	}
	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Skipf("нет подключения к Postgres (%v)", err)
	}
	if err := pool.Ping(context.Background()); err != nil {
		pool.Close()
		t.Skipf("Postgres недоступен (%v)", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

// Ник — второй логин: занятый без учёта регистра даёт ErrNicknameExists,
// а поиск по нику для входа тоже не зависит от регистра.
func TestNicknameUniqueCaseInsensitive(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	r := NewRepository(pool)
	tag := time.Now().UnixNano()
	nick := fmt.Sprintf("Nick%d", tag%1_000_000_000)
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM core.users WHERE email LIKE $1`, fmt.Sprintf("%%_%d@nick.test", tag))
	})

	first, err := usersdomain.NewUser(fmt.Sprintf("a_%d@nick.test", tag), "x", usersdomain.RoleStudent, nick)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Save(ctx, pool, first); err != nil {
		t.Fatalf("первый пользователь: %v", err)
	}

	second, err := usersdomain.NewUser(fmt.Sprintf("b_%d@nick.test", tag), "x", usersdomain.RoleStudent, strings.ToLower(nick))
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Save(ctx, pool, second); !errors.Is(err, usersport.ErrNicknameExists) {
		t.Fatalf("тот же ник в другом регистре: ошибка %v, ожидали ErrNicknameExists", err)
	}

	got, err := r.FindByNickname(ctx, strings.ToUpper(nick))
	if err != nil {
		t.Fatal(err)
	}
	if got == nil || got.ID() != first.ID() {
		t.Fatalf("FindByNickname(%q) = %v, ожидали пользователя %d", strings.ToUpper(nick), got, first.ID())
	}
}

// Аватар: не выбирал — пустой код, сохранённый читается обратно, повтор
// записи ничего не ломает; нет пользователя — found=false.
func TestAvatarRoundTrip(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	r := NewRepository(pool)
	tag := time.Now().UnixNano()
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM core.users WHERE email = $1`, fmt.Sprintf("a_%d@avatar.test", tag))
	})
	u, err := usersdomain.NewUser(fmt.Sprintf("a_%d@avatar.test", tag), "x", usersdomain.RoleStudent, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Save(ctx, pool, u); err != nil {
		t.Fatal(err)
	}

	code, found, err := r.FindAvatar(ctx, u.ID())
	if err != nil || !found || code != "" {
		t.Fatalf("до выбора: %q %v %v", code, found, err)
	}
	for range 2 {
		if err := r.SetAvatar(ctx, u.ID(), "sky.crimson.none.kuwagata"); err != nil {
			t.Fatal(err)
		}
	}
	if code, _, _ := r.FindAvatar(ctx, u.ID()); code != "sky.crimson.none.kuwagata" {
		t.Fatalf("после выбора: %q", code)
	}
	if _, found, err := r.FindAvatar(ctx, -1); err != nil || found {
		t.Fatalf("нет пользователя: %v %v", found, err)
	}
}
