package http

import (
	"context"
	"io"
	"sync/atomic"
	"testing"
	"time"

	sandboxcommand "gitlab.devais.tech/ais/stackforge/services/orchestrator/internal/modules/sandbox/application/command"
	sandboxport "gitlab.devais.tech/ais/stackforge/services/orchestrator/internal/modules/sandbox/application/port"
)

// pipeSession — TerminalSession поверх io.Pipe: тест пишет «вывод шелла» в w.
type pipeSession struct {
	r *io.PipeReader
	w *io.PipeWriter
}

func newPipeSession() *pipeSession {
	r, w := io.Pipe()
	return &pipeSession{r: r, w: w}
}
func (s *pipeSession) Read(p []byte) (int, error)  { return s.r.Read(p) }
func (s *pipeSession) Write(p []byte) (int, error) { return len(p), nil }
func (s *pipeSession) Resize(uint16, uint16) error { return nil }
func (s *pipeSession) Close() error                { return s.r.Close() }

type attachCounter struct {
	sandboxport.Sandbox
	attached atomic.Int32
	session  *pipeSession
}

func (a *attachCounter) AttachTerminal(context.Context, string, uint16, uint16) (sandboxport.TerminalSession, error) {
	a.attached.Add(1)
	return a.session, nil
}

// Повторное подключение к той же песочнице получает тот же шелл, а не новый.
func TestHubReusesShellAcrossReconnects(t *testing.T) {
	sb := &attachCounter{session: newPipeSession()}
	hub := newTerminalHub(sandboxcommand.NewService(sb))

	first, err := hub.acquire("sb1", 80, 24)
	if err != nil {
		t.Fatal(err)
	}
	second, err := hub.acquire("sb1", 100, 30)
	if err != nil {
		t.Fatal(err)
	}
	if first != second || sb.attached.Load() != 1 {
		t.Fatalf("ожидался один шелл, подключений: %d", sb.attached.Load())
	}
}

// Вывод копится в буфере, пока клиента нет, и обрезается до terminalBufferSize.
func TestHubBuffersOutputWithoutClient(t *testing.T) {
	sb := &attachCounter{session: newPipeSession()}
	hub := newTerminalHub(sandboxcommand.NewService(sb))
	pt, err := hub.acquire("sb1", 80, 24)
	if err != nil {
		t.Fatal(err)
	}

	chunk := make([]byte, 64*1024)
	for i := 0; i < 3; i++ {
		if _, err := sb.session.w.Write(chunk); err != nil {
			t.Fatal(err)
		}
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		pt.mu.Lock()
		n := len(pt.buf)
		pt.mu.Unlock()
		if n == terminalBufferSize {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("буфер должен держать ровно %d байт", terminalBufferSize)
}

// Завершение шелла (exit) убирает его из хаба — следующее подключение запустит новый.
func TestHubForgetsFinishedShell(t *testing.T) {
	sb := &attachCounter{session: newPipeSession()}
	hub := newTerminalHub(sandboxcommand.NewService(sb))
	if _, err := hub.acquire("sb1", 80, 24); err != nil {
		t.Fatal(err)
	}
	_ = sb.session.w.Close() // EOF — шелл вышел

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		hub.mu.Lock()
		n := len(hub.terms)
		hub.mu.Unlock()
		if n == 0 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("завершённый шелл остался в хабе")
}
