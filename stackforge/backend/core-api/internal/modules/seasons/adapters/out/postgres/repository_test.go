package postgres

import (
	"context"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	seasonsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/seasons/domain"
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

// Закрытие сезона — условный UPDATE (closed_at IS NULL): при настоящей
// гонке параллельных закрытий выигрывает ровно один, итоги пишутся один
// раз. Проверяется на настоящей БД, фейк такую гонку подделать не может.
func TestCloseSeasonConcurrentIdempotent(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	r := NewRepository(pool)

	var userID int64
	if err := pool.QueryRow(ctx, `INSERT INTO core.users (email, password_hash) VALUES ($1,'x') RETURNING id`,
		fmt.Sprintf("season%d@test.local", time.Now().UnixNano())).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM core.users WHERE id = $1`, userID) })
	period := seasonsdomain.PeriodOf(time.Date(2001, 3, 1, 0, 0, 0, 0, time.UTC))
	pool.Exec(ctx, `DELETE FROM core.seasons WHERE period = $1`, period.Time())
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM core.seasons WHERE period = $1`, period.Time()) })

	if err := r.EnsureSeason(ctx, period); err != nil {
		t.Fatal(err)
	}
	if err := r.EnsureSeason(ctx, period); err != nil {
		t.Fatalf("повторное заведение сезона должно быть no-op: %v", err)
	}
	open, err := r.ListOpenBefore(ctx, period.Next())
	if err != nil {
		t.Fatal(err)
	}
	var seasonID int64
	for _, s := range open {
		if s.Period == period {
			seasonID = s.ID
		}
	}
	if seasonID == 0 {
		t.Fatal("сезон не найден среди открытых")
	}

	standings := []seasonsdomain.Standing{{UserID: userID, Place: 1, Points: 10, Solved: 1}}
	const workers = 8
	var wg sync.WaitGroup
	wins := make(chan bool, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ok, err := r.CloseSeason(ctx, pool, seasonID, time.Now(), &userID, standings)
			if err != nil {
				t.Errorf("CloseSeason: %v", err)
			}
			wins <- ok
		}()
	}
	wg.Wait()
	close(wins)
	won := 0
	for ok := range wins {
		if ok {
			won++
		}
	}
	if won != 1 {
		t.Fatalf("закрыть сезон должен ровно один из %d конкурентов, закрыли %d", workers, won)
	}
	top, _ := r.TopStandings(ctx, seasonID, 10)
	if len(top) != 1 {
		t.Fatalf("итоги записаны ровно один раз, получили %d строк", len(top))
	}
}
