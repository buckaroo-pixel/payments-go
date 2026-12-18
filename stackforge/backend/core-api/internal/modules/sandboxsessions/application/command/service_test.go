package command

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	sandboxsessionsport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/sandboxsessions/application/port"
	sandboxsessionsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/sandboxsessions/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/orchestratorclient"
)

type fakeRepo struct {
	sandboxsessionsport.Repository
	sessions []*sandboxsessionsdomain.Session
}

func (r *fakeRepo) ListByUser(_ context.Context, userID int64) ([]*sandboxsessionsdomain.Session, error) {
	var out []*sandboxsessionsdomain.Session
	for _, s := range r.sessions {
		if s.UserID() == userID {
			out = append(out, s)
		}
	}
	return out, nil
}

func (r *fakeRepo) DeleteSession(_ context.Context, userID, taskID int64, sandboxID string) error {
	kept := r.sessions[:0]
	for _, s := range r.sessions {
		if !(s.UserID() == userID && s.TaskID() == taskID && s.SandboxID() == sandboxID) {
			kept = append(kept, s)
		}
	}
	r.sessions = kept
	return nil
}

// endOthers гасит песочницы студента по другим задачам, не трогая текущую и чужие.
func TestEndOthersDestroysOtherTasksOfUserOnly(t *testing.T) {
	var mu sync.Mutex
	var destroyed []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodDelete {
			mu.Lock()
			destroyed = append(destroyed, r.URL.Path)
			mu.Unlock()
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	now := time.Now()
	repo := &fakeRepo{sessions: []*sandboxsessionsdomain.Session{
		sandboxsessionsdomain.Hydrate(1, 10, 7, "keep", now),
		sandboxsessionsdomain.Hydrate(2, 11, 7, "old-a", now),
		sandboxsessionsdomain.Hydrate(3, 12, 7, "old-b", now),
		sandboxsessionsdomain.Hydrate(4, 11, 8, "someone-else", now),
	}}
	svc := NewService(repo, nil, orchestratorclient.NewClient(srv.URL), time.Hour)

	if err := svc.endOthers(context.Background(), 7, 10); err != nil {
		t.Fatal(err)
	}

	if len(destroyed) != 2 {
		t.Fatalf("ожидалось 2 удаления, получено %v", destroyed)
	}
	left := map[string]bool{}
	for _, s := range repo.sessions {
		left[s.SandboxID()] = true
	}
	if !left["keep"] || !left["someone-else"] || left["old-a"] || left["old-b"] {
		t.Fatalf("неверный остаток сессий: %v", left)
	}
}
