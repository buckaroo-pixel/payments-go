// Package orchestratorclient — тонкий HTTP-клиент core-api к orchestrator.
// Обёртка над его REST-контрактом (см. модули sandbox и judge orchestrator,
// adapters/in/http), а не над деталями go-judge/Docker —
// это и есть стабильная граница между двумя бинарниками монолита.
package orchestratorclient

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

type Client struct {
	baseURL string
	http    *http.Client
}

func NewClient(baseURL string) *Client {
	return &Client{baseURL: baseURL, http: &http.Client{Timeout: 30 * time.Second}}
}

type JudgeSubmitRequest struct {
	SourceCode     string `json:"source_code"`
	LanguageID     int    `json:"language_id"`
	Stdin          string `json:"stdin,omitempty"`
	ExpectedOutput string `json:"expected_output,omitempty"`
	// CPUTimeLimit — секунды (cpu_time_limit); nil — лимит движка проверки
	// по умолчанию (5 с).
	CPUTimeLimit *float64 `json:"cpu_time_limit,omitempty"`
}

type JudgeStatus struct {
	ID          int    `json:"id"`
	Description string `json:"description"`
}

type JudgeResult struct {
	Stdout        *string     `json:"stdout"`
	Stderr        *string     `json:"stderr"`
	CompileOutput *string     `json:"compile_output"`
	Message       *string     `json:"message"`
	Status        JudgeStatus `json:"status"`
}

// JudgeSubmit отправляет код на выполнение через orchestrator (go-judge).
func (c *Client) JudgeSubmit(ctx context.Context, req JudgeSubmitRequest) (*JudgeResult, error) {
	var result JudgeResult
	if err := c.do(ctx, http.MethodPost, "/judge/submit", req, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

type SandboxInfo struct {
	ID        string    `json:"id"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
}

// SandboxCreate поднимает новую песочницу для задачи taskID. ttl решает
// вызывающая сторона (core-api сам знает дефолт платформы и переопределение
// конкретной задачи) — orchestrator только хранит и соблюдает уже готовое
// значение, про Task ничего не знает.
func (c *Client) SandboxCreate(ctx context.Context, taskID string, ttl time.Duration) (*SandboxInfo, error) {
	var info SandboxInfo
	req := map[string]any{"task_id": taskID, "ttl_minutes": int(ttl.Minutes())}
	if err := c.do(ctx, http.MethodPost, "/sandboxes", req, &info); err != nil {
		return nil, err
	}
	return &info, nil
}

func (c *Client) SandboxStatus(ctx context.Context, sandboxID string) (*SandboxInfo, error) {
	var info SandboxInfo
	if err := c.do(ctx, http.MethodGet, "/sandboxes/"+sandboxID, nil, &info); err != nil {
		return nil, err
	}
	return &info, nil
}

func (c *Client) SandboxDestroy(ctx context.Context, sandboxID string) error {
	return c.do(ctx, http.MethodDelete, "/sandboxes/"+sandboxID, nil, nil)
}

type SandboxExecRequest struct {
	Cmd   []string `json:"cmd"`
	Stdin string   `json:"stdin,omitempty"`
}

type SandboxExecResult struct {
	Output   string `json:"output"`
	ExitCode int    `json:"exit_code"`
}

// SandboxExec выполняет команду (чекер-скрипт через stdin) в уже
// поднятой песочнице — orchestrator сам решает, как это сделать (Docker exec
// сейчас, Kata/Firecracker потом), контракт для core-api не меняется.
func (c *Client) SandboxExec(ctx context.Context, sandboxID string, req SandboxExecRequest) (*SandboxExecResult, error) {
	var result SandboxExecResult
	if err := c.do(ctx, http.MethodPost, "/sandboxes/"+sandboxID+"/exec", req, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

// do выполняет запрос к orchestrator. body может быть nil (GET/DELETE без
// тела), out может быть nil (ответ без содержательного тела, например 204).
func (c *Client) do(ctx context.Context, method, path string, body, out any) error {
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("маршалинг запроса к orchestrator %s: %w", path, err)
		}
		reader = bytes.NewReader(data)
	}

	httpReq, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, reader)
	if err != nil {
		return fmt.Errorf("формирование запроса к orchestrator %s: %w", path, err)
	}
	if body != nil {
		httpReq.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.http.Do(httpReq)
	if err != nil {
		return fmt.Errorf("запрос к orchestrator %s: %w", path, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 300 {
		return fmt.Errorf("orchestrator %s ответил статусом %d", path, resp.StatusCode)
	}
	if out == nil {
		return nil
	}
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return fmt.Errorf("разбор ответа orchestrator %s: %w", path, err)
	}
	return nil
}
