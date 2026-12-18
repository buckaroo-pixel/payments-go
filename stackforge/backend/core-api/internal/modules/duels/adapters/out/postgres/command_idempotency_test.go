package postgres_test

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"

	duelspostgres "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/duels/adapters/out/postgres"
	duelscommand "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/duels/application/command"
	duelsport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/duels/application/port"
	duelsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/duels/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db/dbtest"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/event"
)

// defaultRating — стартовый Эло (тот же, что у application).
const defaultRating = 1000

func isInvalid(err error) bool {
	e, ok := apperr.As(err)
	return ok && e.Kind == apperr.KindInvalid
}

// countingPublisher — считает опубликованные события по имени (outbox в
// этих тестах не нужен — важно, сколько раз команда решила опубликовать).
type countingPublisher struct {
	mu     sync.Mutex
	byName map[string]int
}

func (p *countingPublisher) Publish(_ context.Context, _ db.Querier, e event.Event) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.byName == nil {
		p.byName = map[string]int{}
	}
	p.byName[e.Name()]++
	return nil
}

func (p *countingPublisher) count(name string) int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.byName[name]
}

type autoTask struct{}

func (autoTask) Get(_ context.Context, id int64) (*duelsport.Task, error) {
	return &duelsport.Task{ID: id, AutoCheckable: true}, nil
}

type anyUser struct{}

func (anyUser) GetByID(_ context.Context, id int64) (*duelsport.User, error) {
	return &duelsport.User{ID: id}, nil
}

func newRealService(t *testing.T) (*duelscommand.Service, *countingPublisher, *duelspostgres.Repository) {
	pool := dbtest.Pool(t)
	repo := duelspostgres.NewRepository(pool)
	pub := &countingPublisher{}
	return duelscommand.NewService(repo, db.NewTransactor(pool), pub, autoTask{}, anyUser{}), pub, repo
}

// Двойной клик «Вызвать» (в том числе одновременный) — один вызов и одно
// уведомление сопернику: второй запрос получает тот же вызов.
func TestChallengeTwiceReturnsSamePendingDuel(t *testing.T) {
	s, pub, _ := newRealService(t)
	pool := dbtest.Pool(t)
	challenger, opponent := dbtest.User(t, pool), dbtest.User(t, pool)
	taskID := dbtest.Task(t, pool)

	var wg sync.WaitGroup
	ids := make([]int64, 3)
	errs := make([]error, 3)
	for i := range ids {
		wg.Add(1)
		go func() {
			defer wg.Done()
			d, err := s.Challenge(context.Background(), challenger, opponent, taskID, duelsdomain.ModeFriendly)
			errs[i] = err
			if d != nil {
				ids[i] = d.ID()
			}
		}()
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("Challenge #%d: %v", i, err)
		}
		if ids[i] != ids[0] {
			t.Fatalf("вызовы %v — ожидали один и тот же", ids)
		}
	}
	if n := pub.count(duelsdomain.Challenged{}.Name()); n != 1 {
		t.Fatalf("Challenged опубликован %d раз, ожидали 1", n)
	}
}

// Принять и отклонить один вызов одновременно — применяется ровно один
// переход, второй получает ErrNotPending (а не затирает первый).
func TestAcceptDeclineRaceAppliesOne(t *testing.T) {
	s, _, repo := newRealService(t)
	pool := dbtest.Pool(t)
	challenger, opponent := dbtest.User(t, pool), dbtest.User(t, pool)
	taskID := dbtest.Task(t, pool)
	d, err := s.Challenge(context.Background(), challenger, opponent, taskID, duelsdomain.ModeFriendly)
	if err != nil {
		t.Fatal(err)
	}

	var ok, conflict atomic.Int32
	var wg sync.WaitGroup
	for _, act := range []func(context.Context, int64, int64) (*duelsdomain.Duel, error){s.Accept, s.Decline, s.Accept} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := act(context.Background(), opponent, d.ID())
			switch {
			case err == nil:
				ok.Add(1)
			case errors.Is(err, duelsport.ErrNotPending), isInvalid(err):
				conflict.Add(1)
			default:
				t.Errorf("неожиданная ошибка: %v", err)
			}
		}()
	}
	wg.Wait()
	if ok.Load() != 1 || conflict.Load() != 2 {
		t.Fatalf("успешных переходов %d, отказов %d — ожидали 1 и 2", ok.Load(), conflict.Load())
	}
	fresh, err := repo.FindByID(context.Background(), d.ID())
	if err != nil {
		t.Fatal(err)
	}
	if fresh.Status() != duelsdomain.StatusActive && fresh.Status() != duelsdomain.StatusDeclined {
		t.Fatalf("статус %s", fresh.Status())
	}
}

// Один игрок одновременно выигрывает две рейтинговые дуэли (соперники
// сдаются в одну и ту же секунду): обе дельты Эло применяются — вторая от
// рейтинга после первой, а не от одного и того же "до".
func TestConcurrentResolutionsDoNotLoseElo(t *testing.T) {
	s, _, _ := newRealService(t)
	pool := dbtest.Pool(t)
	ctx := context.Background()
	winner := dbtest.User(t, pool)
	loserA, loserB := dbtest.User(t, pool), dbtest.User(t, pool)
	taskID := dbtest.Task(t, pool)

	active := func(opponent int64) int64 {
		var id int64
		if err := pool.QueryRow(ctx, `INSERT INTO core.duels (task_id, challenger_id, opponent_id, mode, status, started_at)
			VALUES ($1, $2, $3, 'ranked', 'active', now()) RETURNING id`, taskID, winner, opponent).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	duelA, duelB := active(loserA), active(loserB)

	var wg sync.WaitGroup
	for _, c := range []struct{ loser, duel int64 }{{loserA, duelA}, {loserB, duelB}} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := s.Concede(ctx, c.loser, c.duel); err != nil {
				t.Errorf("Concede: %v", err)
			}
		}()
	}
	wg.Wait()

	var rating int
	if err := pool.QueryRow(ctx, `SELECT rating FROM core.duel_ratings WHERE user_id = $1`, winner).Scan(&rating); err != nil {
		t.Fatal(err)
	}
	first := duelsdomain.EloDelta(defaultRating, defaultRating)
	second := duelsdomain.EloDelta(defaultRating+first, defaultRating)
	if want := defaultRating + first + second; rating != want {
		t.Fatalf("рейтинг победителя %d, ожидали %d (обе победы, вторая от обновлённого рейтинга)", rating, want)
	}
}

// Повторная капитуляция (двойной клик) — одно разрешение, одно Finished.
func TestConcedeTwicePublishesOnce(t *testing.T) {
	s, pub, _ := newRealService(t)
	pool := dbtest.Pool(t)
	ctx := context.Background()
	a, b := dbtest.User(t, pool), dbtest.User(t, pool)
	taskID := dbtest.Task(t, pool)
	var id int64
	if err := pool.QueryRow(ctx, `INSERT INTO core.duels (task_id, challenger_id, opponent_id, mode, status, started_at)
		VALUES ($1, $2, $3, 'ranked', 'active', now()) RETURNING id`, taskID, a, b).Scan(&id); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _ = s.Concede(ctx, a, id)
		}()
	}
	wg.Wait()
	if n := pub.count(duelsdomain.Finished{}.Name()); n != 1 {
		t.Fatalf("Finished опубликован %d раз, ожидали 1", n)
	}
}
