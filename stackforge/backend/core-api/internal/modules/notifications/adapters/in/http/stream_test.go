package http

import (
	"bufio"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/auth"
	notificationsquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/notifications/application/query"
)

type fakeSignaler struct{ subscribed chan chan struct{} }

func (f *fakeSignaler) Signal(context.Context, int64) error { return nil }

func (f *fakeSignaler) Subscribe(int64) (<-chan struct{}, func()) {
	ch := make(chan struct{}, 1)
	f.subscribed <- ch
	return ch, func() {}
}

// Поток отдаёт text/event-stream и пишет event: changed сразу по сигналу.
func TestStreamPushesChanged(t *testing.T) {
	authSvc := auth.NewService("test-secret", nil)
	token, _, err := authSvc.IssueAccessToken(7, "s@example.test", true, "student")
	if err != nil {
		t.Fatalf("token: %v", err)
	}
	sig := &fakeSignaler{subscribed: make(chan chan struct{}, 1)}
	r := chi.NewRouter()
	r.Use(authSvc.Middleware)
	r.Get("/me/notifications/stream", handleStream(notificationsquery.NewService(nil, sig)))
	srv := httptest.NewServer(r)
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/me/notifications/stream", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	defer res.Body.Close()
	if ct := res.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Fatalf("Content-Type = %q", ct)
	}

	ch := <-sig.subscribed
	ch <- struct{}{}
	sc := bufio.NewScanner(res.Body)
	for sc.Scan() {
		if strings.TrimSpace(sc.Text()) == "event: changed" {
			return
		}
	}
	t.Fatalf("event: changed не пришёл: %v", sc.Err())
}
