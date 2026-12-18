package postgres_test

import (
	"context"
	"sync"
	"testing"

	enrollmentpostgres "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/enrollment/adapters/out/postgres"
	enrollmentcommand "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/enrollment/application/command"
	enrollmentport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/enrollment/application/port"
	enrollmentdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/enrollment/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db/dbtest"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/event"
)

type eventCounter struct {
	mu     sync.Mutex
	byName map[string]int
}

func (p *eventCounter) Publish(_ context.Context, _ db.Querier, e event.Event) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.byName == nil {
		p.byName = map[string]int{}
	}
	p.byName[e.Name()]++
	return nil
}

func (p *eventCounter) count(name string) int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.byName[name]
}

type anyCourse struct{}

func (anyCourse) Get(context.Context, int64) (*enrollmentport.Course, error) {
	return &enrollmentport.Course{Title: "курс"}, nil
}

// Одновременная запись одного студента на курс (добавление в поток и
// погашение приглашения, двойной клик) — одна запись, один StudentEnrolled
// (одно уведомление «Вы записаны»), и ни один запрос не падает.
// Повторный пересчёт с тем же прогрессом — без ProgressUpdated.
func TestEnrollConcurrentAndProgressUnchanged(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	pub := &eventCounter{}
	s := enrollmentcommand.NewService(enrollmentpostgres.NewRepository(pool), db.NewTransactor(pool), pub, anyCourse{})
	userID, courseID := dbtest.User(t, pool), dbtest.Course(t, pool)

	var wg sync.WaitGroup
	ids := make([]int64, 4)
	for i := range ids {
		wg.Add(1)
		go func() {
			defer wg.Done()
			e, err := s.Enroll(ctx, userID, courseID)
			if err != nil {
				t.Errorf("Enroll: %v", err)
				return
			}
			ids[i] = e.ID()
		}()
	}
	wg.Wait()
	for _, id := range ids {
		if id == 0 || id != ids[0] {
			t.Fatalf("энроллы %v — ожидали один", ids)
		}
	}
	if n := pub.count(enrollmentdomain.StudentEnrolled{}.Name()); n != 1 {
		t.Fatalf("StudentEnrolled опубликован %d раз, ожидали 1", n)
	}

	for range 2 {
		if _, err := s.RecomputeProgress(ctx, userID, courseID, 1, 2); err != nil {
			t.Fatal(err)
		}
	}
	if n := pub.count(enrollmentdomain.ProgressUpdated{}.Name()); n != 1 {
		t.Fatalf("ProgressUpdated опубликован %d раз, ожидали 1 (второй пересчёт ничего не меняет)", n)
	}
}
