package postgres_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	sandboxsessionspostgres "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/sandboxsessions/adapters/out/postgres"
	sandboxsessionscommand "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/sandboxsessions/application/command"
	sandboxsessionsport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/sandboxsessions/application/port"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/orchestratorclient"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db/dbtest"
)

// fakeOrchestrator — HTTP-двойник orchestrator: создание медленное (чтобы
// параллельные Start точно пересеклись), живы все созданные и не удалённые.
type fakeOrchestrator struct {
	mu      sync.Mutex
	seq     int
	alive   map[string]bool
	created atomic.Int32
}

func (f *fakeOrchestrator) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	id := strings.TrimPrefix(r.URL.Path, "/sandboxes/")
	switch {
	case r.Method == http.MethodPost && r.URL.Path == "/sandboxes":
		f.mu.Unlock()
		time.Sleep(100 * time.Millisecond)
		f.mu.Lock()
		f.seq++
		f.created.Add(1)
		newID := fmt.Sprintf("sb-%d", f.seq)
		f.alive[newID] = true
		_ = json.NewEncoder(w).Encode(orchestratorclient.SandboxInfo{ID: newID, Status: "running"})
	case r.Method == http.MethodGet:
		status := "stopped"
		if f.alive[id] {
			status = "running"
		}
		_ = json.NewEncoder(w).Encode(orchestratorclient.SandboxInfo{ID: id, Status: status})
	case r.Method == http.MethodDelete:
		delete(f.alive, id)
		w.WriteHeader(http.StatusNoContent)
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func (f *fakeOrchestrator) aliveCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.alive)
}

type sshTask struct{}

func (sshTask) Get(context.Context, int64) (*sandboxsessionsport.Task, error) {
	return &sandboxsessionsport.Task{HasCheckMode: true}, nil
}

// Двойной клик «Запустить» (или вторая вкладка): все запросы получают одну
// и ту же песочницу, лишние контейнеры сразу гасятся — у студента живой
// ровно один. Повторный End — не ошибка.
func TestStartConcurrentKeepsOneSandbox(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	orch := &fakeOrchestrator{alive: map[string]bool{}}
	srv := httptest.NewServer(orch)
	t.Cleanup(srv.Close)
	s := sandboxsessionscommand.NewService(sandboxsessionspostgres.NewRepository(pool), sshTask{}, orchestratorclient.NewClient(srv.URL), time.Hour)
	userID, taskID := dbtest.User(t, pool), dbtest.Task(t, pool)

	var wg sync.WaitGroup
	ids := make([]string, 3)
	for i := range ids {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sess, err := s.Start(ctx, userID, taskID)
			if err != nil {
				t.Errorf("Start: %v", err)
				return
			}
			ids[i] = sess.SandboxID()
		}()
	}
	wg.Wait()
	for _, id := range ids {
		if id == "" || id != ids[0] {
			t.Fatalf("песочницы %v — ожидали одну и ту же", ids)
		}
	}
	if n := orch.aliveCount(); n != 1 {
		t.Fatalf("живых контейнеров %d (создано %d), ожидали 1", n, orch.created.Load())
	}

	for range 2 {
		if err := s.End(ctx, userID, taskID); err != nil {
			t.Fatalf("End: %v", err)
		}
	}
	if n := orch.aliveCount(); n != 0 {
		t.Fatalf("после End живых контейнеров %d", n)
	}
}
