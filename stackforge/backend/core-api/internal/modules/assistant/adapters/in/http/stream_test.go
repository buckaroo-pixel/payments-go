package http

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/auth"
	assistantcommand "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/assistant/application/command"
	assistantport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/assistant/application/port"
	assistantquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/assistant/application/query"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/assistant/application/tool"
	assistantdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/assistant/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
)

type fakeRepo struct{ thread *assistantdomain.Thread }

func (r *fakeRepo) SaveThread(context.Context, db.Querier, *assistantdomain.Thread) error { return nil }
func (r *fakeRepo) FindThread(context.Context, int64) (*assistantdomain.Thread, error) {
	return r.thread, nil
}
func (r *fakeRepo) ListThreadsByUser(context.Context, int64, int, int64) ([]*assistantdomain.Thread, int, error) {
	return nil, 0, nil
}
func (r *fakeRepo) DeleteThread(context.Context, int64) error { return nil }
func (r *fakeRepo) DeleteThreadsByUser(context.Context, int64, []int64) ([]int64, error) {
	return nil, nil
}
func (r *fakeRepo) SetPinnedByUser(context.Context, int64, []int64, bool) ([]int64, error) {
	return nil, nil
}
func (r *fakeRepo) FindMessage(context.Context, int64) (*assistantdomain.Message, error) {
	return nil, nil
}
func (r *fakeRepo) DeleteMessagesFrom(context.Context, db.Querier, int64, int64) error { return nil }
func (r *fakeRepo) SaveMessage(_ context.Context, _ db.Querier, m *assistantdomain.Message) error {
	m.MarkPersisted(1, time.Now())
	return nil
}
func (r *fakeRepo) ListMessagesByThread(context.Context, int64, int, int64) ([]*assistantdomain.Message, int, error) {
	return nil, 0, nil
}
func (r *fakeRepo) RecentMessages(context.Context, int64, int) ([]*assistantdomain.Message, error) {
	return nil, nil
}

type fakeTx struct{}

func (fakeTx) WithinTx(_ context.Context, fn func(db.Querier) error) error { return fn(nil) }

type fakeLLM struct{ reply string }

func (f *fakeLLM) StreamTurn(_ context.Context, _ assistantport.CompletionRequest, onDelta func(string) error) (assistantport.TurnResult, error) {
	for _, chunk := range strings.Fields(f.reply) {
		if err := onDelta(chunk + " "); err != nil {
			return assistantport.TurnResult{}, err
		}
	}
	return assistantport.TurnResult{Text: f.reply}, nil
}

type fakeKnowledge struct{}

func (fakeKnowledge) SearchChunks(context.Context, string, int) ([]assistantport.KnowledgeChunk, error) {
	return nil, nil
}

func noLimit(next http.Handler) http.Handler { return next }

// SSE-ответ Stacky: событие delta на каждый чанк движка, в конце done. Тот
// же стиль теста, что у notifications/adapters/in/http/stream_test.go —
// httptest.NewServer (настоящее соединение, а не ResponseRecorder:
// http.ResponseController/SetWriteDeadline нужен реальный http.Server).
func TestHandleSendMessageStreamsDeltaAndDone(t *testing.T) {
	authSvc := auth.NewService("test-secret", nil)
	token, _, err := authSvc.IssueAccessToken(7, "s@example.test", true, "student")
	if err != nil {
		t.Fatalf("token: %v", err)
	}

	th := assistantdomain.NewThread(7)
	th.MarkPersisted(1, time.Now(), time.Now())
	repo := &fakeRepo{thread: th}
	cmd := assistantcommand.NewService(repo, fakeTx{}, &fakeLLM{reply: "привет мир"}, fakeKnowledge{})
	qry := assistantquery.NewService(repo, nil)

	r := chi.NewRouter()
	r.Use(authSvc.Middleware)
	RegisterRoutes(r, cmd, qry, noLimit)
	srv := httptest.NewServer(r)
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, srv.URL+"/assistant/threads/1/messages", strings.NewReader(`{"text":"привет"}`))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	defer res.Body.Close()
	if ct := res.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Fatalf("Content-Type = %q", ct)
	}

	var sawDelta, sawDone bool
	sc := bufio.NewScanner(res.Body)
	for sc.Scan() {
		switch strings.TrimSpace(sc.Text()) {
		case "event: delta":
			sawDelta = true
		case "event: done":
			sawDone = true
		}
	}
	if err := sc.Err(); err != nil && err != io.EOF {
		t.Fatalf("чтение потока: %v", err)
	}
	if !sawDelta || !sawDone {
		t.Fatalf("sawDelta=%v sawDone=%v", sawDelta, sawDone)
	}
}

// ErrLLMNotConfigured должен прийти событием error, не оборвать соединение
// без ответа.
func TestHandleSendMessageEmitsErrorWhenLLMNotConfigured(t *testing.T) {
	authSvc := auth.NewService("test-secret", nil)
	token, _, err := authSvc.IssueAccessToken(7, "s@example.test", true, "student")
	if err != nil {
		t.Fatalf("token: %v", err)
	}

	th := assistantdomain.NewThread(7)
	th.MarkPersisted(1, time.Now(), time.Now())
	repo := &fakeRepo{thread: th}
	cmd := assistantcommand.NewService(repo, fakeTx{}, nil, fakeKnowledge{})
	qry := assistantquery.NewService(repo, nil)

	r := chi.NewRouter()
	r.Use(authSvc.Middleware)
	RegisterRoutes(r, cmd, qry, noLimit)
	srv := httptest.NewServer(r)
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, srv.URL+"/assistant/threads/1/messages", strings.NewReader(`{"text":"привет"}`))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	defer res.Body.Close()

	var sawError bool
	sc := bufio.NewScanner(res.Body)
	for sc.Scan() {
		if strings.TrimSpace(sc.Text()) == "event: error" {
			sawError = true
		}
	}
	if !sawError {
		t.Fatal("ожидали event: error")
	}
}

// toolLLM просит один вызов инструмента, а со второго обращения отвечает текстом.
type toolLLM struct{ calls int }

func (l *toolLLM) StreamTurn(_ context.Context, _ assistantport.CompletionRequest, onDelta func(string) error) (assistantport.TurnResult, error) {
	l.calls++
	if l.calls == 1 {
		return assistantport.TurnResult{ToolCalls: []assistantport.ToolCall{{ID: "c1", Name: "ping", Arguments: "{}"}}}, nil
	}
	_ = onDelta("готово")
	return assistantport.TurnResult{Text: "готово"}, nil
}

type pingTool struct{}

func (pingTool) Spec() assistantport.ToolSpec {
	return assistantport.ToolSpec{Name: "ping", Description: "d", Parameters: json.RawMessage(`{"type":"object"}`)}
}
func (pingTool) Label(json.RawMessage) string { return "Пингую" }
func (pingTool) Run(context.Context, assistantport.Actor, json.RawMessage) (tool.Result, error) {
	return tool.Result{
		Text: "pong", Summary: "Найдено: 1",
		Cards: []assistantdomain.Card{{Kind: "task", ID: 5, Title: "Рекурсия", Meta: "8 кю", Href: "/missions/5"}},
	}, nil
}

// Шаги агента идут SSE-событиями step_start / step_done (с карточками) между
// началом ответа и done; done несёт id сообщений.
func TestHandleSendMessageStreamsAgentSteps(t *testing.T) {
	authSvc := auth.NewService("test-secret", nil)
	token, _, err := authSvc.IssueAccessToken(7, "s@example.test", true, "student")
	if err != nil {
		t.Fatal(err)
	}
	th := assistantdomain.NewThread(7)
	th.MarkPersisted(1, time.Now(), time.Now())
	repo := &fakeRepo{thread: th}
	cmd := assistantcommand.NewService(repo, fakeTx{}, &toolLLM{}, fakeKnowledge{}).WithTools(tool.NewRegistry(pingTool{}))

	r := chi.NewRouter()
	r.Use(authSvc.Middleware)
	RegisterRoutes(r, cmd, assistantquery.NewService(repo, nil), noLimit)
	srv := httptest.NewServer(r)
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, srv.URL+"/assistant/threads/1/messages", strings.NewReader(`{"text":"найди"}`))
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	body := string(raw)

	var order []string
	for _, line := range strings.Split(body, "\n") {
		if name, ok := strings.CutPrefix(line, "event: "); ok {
			order = append(order, name)
		}
	}
	if got := strings.Join(order, ","); got != "step_start,step_done,delta,done" {
		t.Fatalf("порядок событий: %s\n%s", got, body)
	}
	if !strings.Contains(body, `"label":"Пингую"`) || !strings.Contains(body, `"summary":"Найдено: 1"`) || !strings.Contains(body, `"href":"/missions/5"`) {
		t.Fatalf("в событиях нет подписи, сводки или карточки:\n%s", body)
	}
}
