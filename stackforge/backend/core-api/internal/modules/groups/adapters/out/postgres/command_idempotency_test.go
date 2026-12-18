package postgres_test

import (
	"context"
	"sync"
	"testing"

	groupspostgres "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/groups/adapters/out/postgres"
	groupscommand "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/groups/application/command"
	groupsport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/groups/application/port"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db/dbtest"
)

type liveCourse struct{}

func (liveCourse) Get(_ context.Context, id int64) (*groupsport.Course, error) {
	return &groupsport.Course{ID: id, Title: "курс", State: "live"}, nil
}

// Двойной клик «Создать поток» — один поток; другое название — новый.
func TestCreateGroupRepeatReturnsSameGroup(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	s := groupscommand.NewService(groupspostgres.NewRepository(pool), db.NewTransactor(pool), liveCourse{}, nil, nil, nil, nil)
	owner, courseID := dbtest.User(t, pool), dbtest.Course(t, pool)

	var wg sync.WaitGroup
	ids := make([]int64, 3)
	for i := range ids {
		wg.Add(1)
		go func() {
			defer wg.Done()
			g, err := s.Create(ctx, "ИВТ-21", "МГТУ", "осень 2026", courseID, owner)
			if err != nil {
				t.Errorf("Create: %v", err)
				return
			}
			ids[i] = g.ID()
		}()
	}
	wg.Wait()
	if ids[0] == 0 || ids[1] != ids[0] || ids[2] != ids[0] {
		t.Fatalf("потоки %v — ожидали один", ids)
	}
	other, err := s.Create(ctx, "ИВТ-22", "МГТУ", "осень 2026", courseID, owner)
	if err != nil || other.ID() == ids[0] {
		t.Fatalf("другое название — новый поток: id=%d err=%v", other.ID(), err)
	}
}
