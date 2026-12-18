package postgres

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// testPool — реальный Postgres: поиск опирается на ILIKE/similarity и
// pg_trgm, фейком это не проверить. Пропускается, если БД недоступна.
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

func seedCourse(t *testing.T, pool *pgxpool.Pool, tag, title, desc, state string) {
	t.Helper()
	slug := fmt.Sprintf("srch-%s-%d", tag, time.Now().UnixNano())
	if _, err := pool.Exec(context.Background(),
		`INSERT INTO core.courses (slug, title, description, type, state) VALUES ($1,$2,$3,'code_judge',$4)`, slug, title, desc, state); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pool.Exec(context.Background(), `DELETE FROM core.courses WHERE slug = $1`, slug) })
}

func TestSearchVisibilityAndRanking(t *testing.T) {
	pool := testPool(t)
	r := NewRepository(pool)
	ctx := context.Background()
	key := fmt.Sprintf("zqx%d", time.Now().UnixNano()%1_000_000)

	seedCourse(t, pool, "a", "Введение в "+key, "описание", "live")
	seedCourse(t, pool, "b", key, "точное совпадение", "live")
	seedCourse(t, pool, "c", key+" продвинутый", "префикс", "live")
	seedCourse(t, pool, "d", "Другое", "упоминает "+key+" в описании", "live")
	seedCourse(t, pool, "e", key+" черновик", "скрыт", "draft")

	got, err := r.Search(ctx, key, false, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 4 {
		t.Fatalf("без черновика ожидали 4 курса, получили %d", len(got))
	}
	if got[0].Title() != key || got[1].Title() != key+" продвинутый" {
		t.Errorf("порядок: точное совпадение, затем префикс; получили %q, %q", got[0].Title(), got[1].Title())
	}
	withDrafts, _ := r.Search(ctx, key, true, 10)
	if len(withDrafts) != 5 {
		t.Errorf("admin видит и черновик: %d", len(withDrafts))
	}
	limited, _ := r.Search(ctx, key, true, 2)
	if len(limited) != 2 {
		t.Errorf("limit не соблюдён: %d", len(limited))
	}
}

func TestSearchTreatsWildcardsLiterally(t *testing.T) {
	pool := testPool(t)
	r := NewRepository(pool)
	key := fmt.Sprintf("wc%d", time.Now().UnixNano()%1_000_000)
	seedCourse(t, pool, "w", key+" 100% готово", "d", "live")
	seedCourse(t, pool, "x", key+" 100 готово", "d", "live")

	got, err := r.Search(context.Background(), key+" 100%", false, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("«%%» в запросе — обычный символ, а не маска: нашли %d", len(got))
	}
	none, _ := r.Search(context.Background(), key+" _00", false, 10)
	if len(none) != 0 {
		t.Errorf("«_» — обычный символ: нашли %d", len(none))
	}
}
