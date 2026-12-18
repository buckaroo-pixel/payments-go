package postgres_test

import (
	"context"
	"sync"
	"testing"

	submissionspostgres "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/submissions/adapters/out/postgres"
	submissionscommand "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/submissions/application/command"
	submissionsport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/submissions/application/port"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db/dbtest"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/event"
)

type manualTask struct{ submissionsport.TaskReader }

func (manualTask) Get(_ context.Context, id int64) (*submissionsport.Task, error) {
	mode := submissionsport.CheckModeManual
	return &submissionsport.Task{ID: id, CheckMode: &mode}, nil
}

type noSandbox struct{}

func (noSandbox) End(context.Context, int64, int64) error { return nil }

type noDuel struct{}

func (noDuel) FindActiveDuelID(context.Context, int64, int64) (*int64, error) { return nil, nil }

type nopPublisher struct{}

func (nopPublisher) Publish(context.Context, db.Querier, event.Event) error { return nil }

// Двойной клик «Отправить на проверку» — одна строка в очереди учителя:
// повтор в окне возвращает уже созданный сабмит.
func TestSubmitManualRepeatReturnsSameSubmission(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	s := submissionscommand.NewService(submissionspostgres.NewRepository(pool), db.NewTransactor(pool), nopPublisher{},
		manualTask{}, nil, nil, noSandbox{}, nil, noDuel{})
	userID, taskID := dbtest.User(t, pool), dbtest.Task(t, pool)

	var wg sync.WaitGroup
	ids := make([]int64, 3)
	for i := range ids {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sub, err := s.SubmitManual(ctx, userID, taskID)
			if err != nil {
				t.Errorf("SubmitManual: %v", err)
				return
			}
			ids[i] = sub.ID()
		}()
	}
	wg.Wait()
	if ids[0] == 0 || ids[1] != ids[0] || ids[2] != ids[0] {
		t.Fatalf("сабмиты %v — ожидали один", ids)
	}
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM core.submissions WHERE user_id = $1 AND task_id = $2`, userID, taskID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("строк в очереди %d, ожидали 1", n)
	}
}
