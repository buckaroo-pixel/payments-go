package postgres

import (
	"context"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	duelsport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/duels/application/port"
	duelsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/duels/domain"
)

// testPool — реальный Postgres, не мок: ResolveActiveDuel защищает переход
// от двойного применения условным UPDATE (status = 'active' в WHERE), и это
// свойство проверяется по построению только при настоящей гонке двух
// одновременных запросов к настоящей БД — фейковый репозиторий такую гонку
// подделать не может (см. CLAUDE.md, Волна 2, Блок 1). Пропускается, если
// локальный Postgres недоступен (например, в CI, где go test пока не
// запускается вообще — см. .gitlab-ci.yml).
func testPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = "postgres://stackforge:stackforge@localhost:5432/stackforge?sslmode=disable"
	}
	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Skipf("нет подключения к Postgres (%v) — пропускаем интеграционный тест", err)
	}
	if err := pool.Ping(context.Background()); err != nil {
		pool.Close()
		t.Skipf("Postgres недоступен (%v) — пропускаем интеграционный тест", err)
	}
	// Регистрируется до seedActiveRankedDuel — t.Cleanup выполняется в
	// порядке LIFO, поэтому закрытие пула отработает последним, уже после
	// того, как cleanup сидинга сходит в базу за удалением тестовых строк.
	t.Cleanup(pool.Close)
	return pool
}

// seedActiveRankedDuel — минимальный валидный граф для ResolveActiveDuel:
// два пользователя, задача, активная рейтинговая дуэль между ними. cleanup
// удаляет всё за собой (пользователи каскадно тянут дуэль и снимки
// рейтинга, задачу удаляем отдельно).
func seedActiveRankedDuel(t *testing.T, ctx context.Context, pool *pgxpool.Pool) (duelID, challengerID, opponentID, taskID int64) {
	t.Helper()
	unique := time.Now().UnixNano()

	err := pool.QueryRow(ctx, `
		INSERT INTO core.users (email, password_hash, role)
		VALUES ($1, 'x', 'student') RETURNING id`,
		fmt.Sprintf("duel-test-challenger-%d@example.com", unique)).Scan(&challengerID)
	if err != nil {
		t.Fatalf("создание challenger: %v", err)
	}
	err = pool.QueryRow(ctx, `
		INSERT INTO core.users (email, password_hash, role)
		VALUES ($1, 'x', 'student') RETURNING id`,
		fmt.Sprintf("duel-test-opponent-%d@example.com", unique)).Scan(&opponentID)
	if err != nil {
		t.Fatalf("создание opponent: %v", err)
	}
	err = pool.QueryRow(ctx, `
		INSERT INTO core.tasks (slug, title, difficulty, type)
		VALUES ($1, 'тестовая задача', 'easy', 'code_judge') RETURNING id`,
		fmt.Sprintf("duel-test-task-%d", unique)).Scan(&taskID)
	if err != nil {
		t.Fatalf("создание задачи: %v", err)
	}
	err = pool.QueryRow(ctx, `
		INSERT INTO core.duels (task_id, challenger_id, opponent_id, mode, status, started_at)
		VALUES ($1, $2, $3, 'ranked', 'active', now()) RETURNING id`,
		taskID, challengerID, opponentID).Scan(&duelID)
	if err != nil {
		t.Fatalf("создание дуэли: %v", err)
	}

	t.Cleanup(func() {
		// core.users -> core.duels/core.duel_ratings идут ON DELETE CASCADE.
		if _, err := pool.Exec(ctx, `DELETE FROM core.users WHERE id = ANY($1)`, []int64{challengerID, opponentID}); err != nil {
			t.Errorf("очистка пользователей теста: %v", err)
		}
		if _, err := pool.Exec(ctx, `DELETE FROM core.tasks WHERE id = $1`, taskID); err != nil {
			t.Errorf("очистка задачи теста: %v", err)
		}
	})
	return duelID, challengerID, opponentID, taskID
}

// TestResolveActiveDuelConcurrentIdempotent — два параллельных разрешения
// одной и той же дуэли (ровно то, что происходит в проде, когда оба
// участника опрашивают комнату каждые 4с и оба видят один и тот же истёкший
// дедлайн). Требование пользователя: не тест "по построению" — здесь
// действительно две горутины бьются за одну строку через настоящий
// Postgres, синхронизированные барьером, чтобы гонка была реальной, а не
// последовательной. Ожидание: ровно один вызов получает ok=true и
// единственное применение рейтинга — не два, не ноль.
func TestResolveActiveDuelConcurrentIdempotent(t *testing.T) {
	ctx := context.Background()
	pool := testPool(t)
	repo := NewRepository(pool)

	duelID, challengerID, opponentID, _ := seedActiveRankedDuel(t, ctx, pool)

	// Два РАЗНЫХ исхода, как если бы два конкурентных запроса независимо
	// посчитали разный результат (в проде такого не бывает — счёт
	// детерминирован, — но для теста это делает финальное состояние базы
	// однозначным свидетелем того, что применился ровно один вызов, а не
	// смесь обоих).
	winnerA, winnerB := challengerID, opponentID
	chBeforeA, chAfterA := 1000, 1016
	opBeforeA, opAfterA := 1000, 984
	outcomeA := duelsport.ResolveOutcome{
		WinnerID: &winnerA, FinishedAt: time.Now(),
		ChallengerRatingBefore: &chBeforeA, ChallengerRatingAfter: &chAfterA,
		OpponentRatingBefore: &opBeforeA, OpponentRatingAfter: &opAfterA,
	}
	chBeforeB, chAfterB := 1000, 984
	opBeforeB, opAfterB := 1000, 1016
	outcomeB := duelsport.ResolveOutcome{
		WinnerID: &winnerB, FinishedAt: time.Now(),
		ChallengerRatingBefore: &chBeforeB, ChallengerRatingAfter: &chAfterB,
		OpponentRatingBefore: &opBeforeB, OpponentRatingAfter: &opAfterB,
	}

	var wg sync.WaitGroup
	start := make(chan struct{})
	results := make([]bool, 2)
	errs := make([]error, 2)

	wg.Add(2)
	go func() {
		defer wg.Done()
		<-start
		ok, err := repo.ResolveActiveDuel(ctx, pool, duelID, challengerID, opponentID, duelsdomain.StatusExpired, outcomeA)
		results[0], errs[0] = ok, err
	}()
	go func() {
		defer wg.Done()
		<-start
		ok, err := repo.ResolveActiveDuel(ctx, pool, duelID, challengerID, opponentID, duelsdomain.StatusExpired, outcomeB)
		results[1], errs[1] = ok, err
	}()
	close(start)
	wg.Wait()

	if errs[0] != nil || errs[1] != nil {
		t.Fatalf("ResolveActiveDuel не должен возвращать ошибку в конкурентном сценарии: %v, %v", errs[0], errs[1])
	}
	if results[0] == results[1] {
		t.Fatalf("ровно один из двух конкурентных вызовов должен получить ok=true, получили %v и %v", results[0], results[1])
	}

	// Победивший вызов определяет, какой исход применился.
	winningOutcome := outcomeA
	if results[1] {
		winningOutcome = outcomeB
	}

	var status string
	var winnerID *int64
	err := pool.QueryRow(ctx, `SELECT status, winner_id FROM core.duels WHERE id = $1`, duelID).Scan(&status, &winnerID)
	if err != nil {
		t.Fatalf("чтение итоговой дуэли: %v", err)
	}
	if status != string(duelsdomain.StatusExpired) {
		t.Errorf("status = %v, ожидали expired", status)
	}
	if winnerID == nil || *winnerID != *winningOutcome.WinnerID {
		t.Errorf("winner_id = %v, ожидали %d (от победившего вызова)", winnerID, *winningOutcome.WinnerID)
	}

	// Рейтинг должен отражать РОВНО применённый исход, без следов
	// проигравшего конкурентного вызова (не смесь, не двойное применение).
	var chRating, opRating int
	if err := pool.QueryRow(ctx, `SELECT rating FROM core.duel_ratings WHERE user_id = $1`, challengerID).Scan(&chRating); err != nil {
		t.Fatalf("чтение рейтинга challenger: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT rating FROM core.duel_ratings WHERE user_id = $1`, opponentID).Scan(&opRating); err != nil {
		t.Fatalf("чтение рейтинга opponent: %v", err)
	}
	if chRating != *winningOutcome.ChallengerRatingAfter {
		t.Errorf("рейтинг challenger = %d, ожидали %d (ровно один исход, не смесь)", chRating, *winningOutcome.ChallengerRatingAfter)
	}
	if opRating != *winningOutcome.OpponentRatingAfter {
		t.Errorf("рейтинг opponent = %d, ожидали %d (ровно один исход, не смесь)", opRating, *winningOutcome.OpponentRatingAfter)
	}
}

// TestResolveActiveDuelNoOpWhenNotActive — вторичная (не конкурентная)
// проверка того же CAS: вызов на уже неактивной дуэли — обычный no-op с
// ok=false, ни один побочный эффект не применяется.
func TestResolveActiveDuelNoOpWhenNotActive(t *testing.T) {
	ctx := context.Background()
	pool := testPool(t)
	repo := NewRepository(pool)

	duelID, challengerID, opponentID, _ := seedActiveRankedDuel(t, ctx, pool)
	if _, err := pool.Exec(ctx, `UPDATE core.duels SET status = 'cancelled' WHERE id = $1`, duelID); err != nil {
		t.Fatalf("подготовка отменённой дуэли: %v", err)
	}

	winnerID := challengerID
	ratingBefore, ratingAfter := 1000, 1016
	ok, err := repo.ResolveActiveDuel(ctx, pool, duelID, challengerID, opponentID, duelsdomain.StatusExpired, duelsport.ResolveOutcome{
		WinnerID: &winnerID, FinishedAt: time.Now(),
		ChallengerRatingBefore: &ratingBefore, ChallengerRatingAfter: &ratingAfter,
		OpponentRatingBefore: &ratingBefore, OpponentRatingAfter: &ratingBefore,
	})
	if err != nil {
		t.Fatalf("ResolveActiveDuel неожиданно вернул ошибку: %v", err)
	}
	if ok {
		t.Error("ResolveActiveDuel не должен применяться к неактивной дуэли")
	}

	var status string
	if err := pool.QueryRow(ctx, `SELECT status FROM core.duels WHERE id = $1`, duelID).Scan(&status); err != nil {
		t.Fatalf("чтение статуса дуэли: %v", err)
	}
	if status != "cancelled" {
		t.Errorf("status = %v, не должен был измениться", status)
	}

	var count int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM core.duel_ratings WHERE user_id = ANY($1)`, []int64{challengerID, opponentID}).Scan(&count); err != nil {
		t.Fatalf("проверка отсутствия рейтинга: %v", err)
	}
	if count != 0 {
		t.Errorf("рейтинг не должен был записаться, найдено строк: %d", count)
	}
}

// TestRatingDeltas — изменение рейтинга со стороны каждого участника
// (противоположные знаки), дуэль без снимка в карту не попадает, чужая
// дуэль — тоже.
func TestRatingDeltas(t *testing.T) {
	ctx := context.Background()
	pool := testPool(t)
	repo := NewRepository(pool)

	duelID, challengerID, opponentID, _ := seedActiveRankedDuel(t, ctx, pool)

	empty, err := repo.RatingDeltas(ctx, []int64{duelID}, challengerID)
	if err != nil {
		t.Fatalf("RatingDeltas до разрешения: %v", err)
	}
	if len(empty) != 0 {
		t.Fatalf("у неразрешённой дуэли снимка нет, получено %v", empty)
	}

	winner := challengerID
	chBefore, chAfter, opBefore, opAfter := 1000, 1016, 1010, 994
	ok, err := repo.ResolveActiveDuel(ctx, pool, duelID, challengerID, opponentID, duelsdomain.StatusFinished, duelsport.ResolveOutcome{
		WinnerID: &winner, FinishedAt: time.Now(),
		ChallengerRatingBefore: &chBefore, ChallengerRatingAfter: &chAfter,
		OpponentRatingBefore: &opBefore, OpponentRatingAfter: &opAfter,
	})
	if err != nil || !ok {
		t.Fatalf("ResolveActiveDuel: ok=%v err=%v", ok, err)
	}

	for userID, want := range map[int64]int{challengerID: 16, opponentID: -16} {
		got, err := repo.RatingDeltas(ctx, []int64{duelID}, userID)
		if err != nil {
			t.Fatalf("RatingDeltas(%d): %v", userID, err)
		}
		if got[duelID] != want || len(got) != 1 {
			t.Errorf("RatingDeltas(%d) = %v, want {%d: %d}", userID, got, duelID, want)
		}
	}

	stranger, err := repo.RatingDeltas(ctx, []int64{duelID}, -1)
	if err != nil {
		t.Fatalf("RatingDeltas чужой: %v", err)
	}
	if len(stranger) != 0 {
		t.Errorf("чужая дуэль не должна попадать в карту, получено %v", stranger)
	}
}
