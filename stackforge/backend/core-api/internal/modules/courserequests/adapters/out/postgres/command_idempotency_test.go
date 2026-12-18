package postgres_test

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"

	crpostgres "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/courserequests/adapters/out/postgres"
	crcommand "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/courserequests/application/command"
	crport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/courserequests/application/port"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db/dbtest"
)

type ownGroup struct{ id, courseID, ownerID int64 }

func (g ownGroup) Get(context.Context, int64) (*crport.Group, error) {
	return &crport.Group{ID: g.id, CourseID: g.courseID, OwnerID: g.ownerID}, nil
}

// Двойная отправка заявки — одна заявка; два админа берут её в работу
// одновременно — берёт один; устаревшее «взять в работу» не открывает уже
// закрытую заявку.
func TestCourseRequestCreateAndTransitions(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	owner, adminA, adminB := dbtest.User(t, pool), dbtest.User(t, pool), dbtest.User(t, pool)
	courseID := dbtest.Course(t, pool)
	var groupID int64
	if err := pool.QueryRow(ctx, `INSERT INTO core.groups (name, institution, term, course_id, owner_id) VALUES ('Поток', 'ВУЗ', '2026', $1, $2) RETURNING id`,
		courseID, owner).Scan(&groupID); err != nil {
		t.Fatal(err)
	}
	repo := crpostgres.NewRepository(pool)
	s := crcommand.NewService(repo, db.NewTransactor(pool), ownGroup{id: groupID, courseID: courseID, ownerID: owner})

	var wg sync.WaitGroup
	ids := make([]int64, 3)
	for i := range ids {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r, err := s.Create(ctx, owner, false, groupID, "добавьте задачу про циклы")
			if err != nil {
				t.Errorf("Create: %v", err)
				return
			}
			ids[i] = r.ID()
		}()
	}
	wg.Wait()
	if ids[0] == 0 || ids[1] != ids[0] || ids[2] != ids[0] {
		t.Fatalf("заявки %v — ожидали одну", ids)
	}
	reqID := ids[0]

	stale, err := repo.FindByID(ctx, reqID) // прочитана, пока заявка ещё new
	if err != nil {
		t.Fatal(err)
	}

	var ok, conflicts atomic.Int32
	for _, admin := range []int64{adminA, adminB} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			err := s.Claim(ctx, admin, reqID)
			if err == nil {
				ok.Add(1)
				return
			}
			if e, isApp := apperr.As(err); isApp && e.Kind == apperr.KindConflict {
				conflicts.Add(1)
				return
			}
			t.Errorf("Claim: %v", err)
		}()
	}
	wg.Wait()
	if ok.Load() != 1 || conflicts.Load() != 1 {
		t.Fatalf("взяли %d, отказов %d — ожидали 1 и 1", ok.Load(), conflicts.Load())
	}

	if err := s.Close(ctx, reqID); err != nil {
		t.Fatal(err)
	}
	if err := stale.Claim(adminA); err != nil {
		t.Fatal(err)
	}
	if err := repo.Save(ctx, pool, stale); !errors.Is(err, crport.ErrConcurrentChange) {
		t.Fatalf("устаревшее «взять в работу» после закрытия: %v, ожидали ErrConcurrentChange", err)
	}
}
