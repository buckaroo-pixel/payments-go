package postgres

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	demorequestsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/demorequests/domain"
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

// Заявка сохраняется, статус меняется, фильтр по статусу работает, пустой
// результат — [], не nil.
func TestDemoRequestRepository(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	r := NewRepository(pool)
	email := fmt.Sprintf("demo_%d@repo.test", time.Now().UnixNano())
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM core.demo_requests WHERE email = $1`, email) })

	d, err := demorequestsdomain.NewDemoRequest("Тестовый вуз", "Проверка Репозитория", email, "+7 900 000-00-00", "хотим демо")
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Save(ctx, pool, d); err != nil || d.ID() == 0 {
		t.Fatalf("Save: %v id=%d", err, d.ID())
	}
	if err := d.SetState(demorequestsdomain.StateInProgress); err != nil {
		t.Fatal(err)
	}
	if err := r.Save(ctx, pool, d); err != nil {
		t.Fatal(err)
	}
	got, err := r.FindByID(ctx, d.ID())
	if err != nil || got == nil || got.State() != demorequestsdomain.StateInProgress || got.Phone() != "+7 900 000-00-00" {
		t.Fatalf("FindByID: %+v err=%v", got, err)
	}
	list, _, err := r.List(ctx, demorequestsdomain.StateInProgress, 100, d.ID()+1)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, x := range list {
		found = found || x.ID() == d.ID()
	}
	if !found {
		t.Error("заявка не нашлась в списке по статусу")
	}
	d.MarkSentToCRM("d_42", "c_42", time.Now())
	if err := r.SaveCRM(ctx, d); err != nil {
		t.Fatal(err)
	}
	got, err = r.FindByID(ctx, d.ID())
	if err != nil || !got.InCRM() || got.CRMDealID() != "d_42" || got.CRMContactID() != "c_42" || got.CRMSyncedAt() == nil || got.State() != demorequestsdomain.StateInProgress {
		t.Fatalf("SaveCRM: %+v err=%v", got, err)
	}

	missing, err := r.FindByID(ctx, -1)
	if err != nil || missing != nil {
		t.Errorf("несуществующая заявка: %v %v", missing, err)
	}
}

// Страницы заявок: свежие сверху, курсор продолжает без пропусков и
// повторов, total — по фильтру (не меньше своих заявок: база общая с
// параллельными тестами других пакетов).
func TestDemoRequestListPaginates(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	r := NewRepository(pool)
	email := fmt.Sprintf("demo_page_%d@repo.test", time.Now().UnixNano())
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM core.demo_requests WHERE email = $1`, email) })

	var ids []int64
	for range 3 {
		d, err := demorequestsdomain.NewDemoRequest("Тестовый вуз", "Проверка Страниц", email, "", "")
		if err != nil {
			t.Fatal(err)
		}
		if err := r.Save(ctx, pool, d); err != nil {
			t.Fatal(err)
		}
		if err := d.SetState(demorequestsdomain.StateClosed); err != nil {
			t.Fatal(err)
		}
		if err := r.Save(ctx, pool, d); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, d.ID())
	}

	first, total, err := r.List(ctx, demorequestsdomain.StateClosed, 2, ids[2]+1)
	if err != nil {
		t.Fatal(err)
	}
	if total < 3 || len(first) != 2 || first[0].ID() != ids[2] || first[1].ID() != ids[1] {
		t.Fatalf("стр. 1: total %d, %d строк — ожидали свои %d, %d", total, len(first), ids[2], ids[1])
	}
	second, _, err := r.List(ctx, demorequestsdomain.StateClosed, 2, first[1].ID())
	if err != nil {
		t.Fatal(err)
	}
	if len(second) == 0 || second[0].ID() != ids[0] {
		t.Fatalf("стр. 2 начинается не с %d", ids[0])
	}
}
