package postgres_test

import (
	"context"
	"testing"
	"time"

	taskspostgres "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/tasks/adapters/out/postgres"
	taskscommand "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/tasks/application/command"
	tasksdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/tasks/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db/dbtest"
)

// allRunsMatched — все три контрольных прогона сошлись с ожиданием.
type allRunsMatched struct{}

func (allRunsMatched) LatestControlRun(_ context.Context, _ int64, kind string, _ time.Time) (bool, bool, error) {
	return tasksdomain.ControlRunKind(kind).ExpectPassed(), true, nil
}

// Двойной клик «Отметить проверенной» — оба раза успех, updated_at не
// сдвигается (иначе засчитанные прогоны тут же "устарели" бы и второй
// клик получил бы «не сошлись контрольные прогоны»).
func TestVerifyIsIdempotent(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	repo := taskspostgres.NewRepository(pool)
	s := taskscommand.NewService(repo, db.NewTransactor(pool), nil, nil, nil, allRunsMatched{})
	taskID := dbtest.Task(t, pool)

	before, err := repo.FindTaskByID(ctx, taskID)
	if err != nil || before.Verified() {
		t.Fatalf("исходная задача: verified=%v err=%v", before.Verified(), err)
	}
	for i := range 2 {
		got, err := s.Verify(ctx, taskID)
		if err != nil || !got.Verified() {
			t.Fatalf("Verify #%d: verified=%v err=%v", i+1, got != nil && got.Verified(), err)
		}
	}
	after, err := repo.FindTaskByID(ctx, taskID)
	if err != nil {
		t.Fatal(err)
	}
	if !after.UpdatedAt().Equal(before.UpdatedAt()) {
		t.Fatalf("updated_at сдвинулся: %v -> %v", before.UpdatedAt(), after.UpdatedAt())
	}
}

// Задачу изменили между подсчётом прогонов и записью — отметка не ставится.
func TestMarkVerifiedRejectsStaleTask(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	repo := taskspostgres.NewRepository(pool)
	taskID := dbtest.Task(t, pool)
	stale, err := repo.FindTaskByID(ctx, taskID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE core.tasks SET updated_at = now() + interval '1 second' WHERE id = $1`, taskID); err != nil {
		t.Fatal(err)
	}
	ok, err := repo.MarkVerified(ctx, pool, taskID, time.Now(), stale.UpdatedAt())
	if err != nil || ok {
		t.Fatalf("MarkVerified по устаревшей версии: ok=%v err=%v, ожидали отказ", ok, err)
	}
	s := taskscommand.NewService(repo, db.NewTransactor(pool), nil, nil, nil, allRunsMatched{})
	if _, err := s.Verify(ctx, taskID); err != nil {
		if e, isApp := apperr.As(err); !isApp || e.Kind != apperr.KindConflict {
			t.Fatalf("Verify: %v", err)
		}
	}
}
