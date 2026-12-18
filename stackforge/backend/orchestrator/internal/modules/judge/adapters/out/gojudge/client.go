package gojudge

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

// Типы REST API go-judge (POST /run, DELETE /file/{id}) — только нужные
// поля; полное описание — https://docs.goj.ac/api и cmd/go-judge/model в
// исходниках go-judge.

// cmdFile — файл программы: содержимое (content), файл из кэша go-judge
// (fileId) или сборщик вывода (name + max) для stdout/stderr.
type cmdFile struct {
	Content *string `json:"content,omitempty"`
	FileID  *string `json:"fileId,omitempty"`
	Name    *string `json:"name,omitempty"`
	Max     *int64  `json:"max,omitempty"`
}

// cmd — одна программа: аргументы, окружение, stdin/stdout/stderr (files
// по номерам дескрипторов), лимиты (время — наносекунды, память — байты) и
// файлы на вход/выход.
type cmd struct {
	Args          []string           `json:"args"`
	Env           []string           `json:"env,omitempty"`
	Files         []*cmdFile         `json:"files"`
	CPULimit      uint64             `json:"cpuLimit"`
	ClockLimit    uint64             `json:"clockLimit"`
	MemoryLimit   uint64             `json:"memoryLimit"`
	StackLimit    uint64             `json:"stackLimit,omitempty"`
	ProcLimit     uint64             `json:"procLimit"`
	CopyIn        map[string]cmdFile `json:"copyIn,omitempty"`
	CopyOutCached []string           `json:"copyOutCached,omitempty"`
}

type runRequest struct {
	Cmd []cmd `json:"cmd"`
}

// Статусы результата go-judge (строки envexec.Status).
const (
	gjAccepted         = "Accepted"
	gjMemoryLimit      = "Memory Limit Exceeded"
	gjTimeLimit        = "Time Limit Exceeded"
	gjOutputLimit      = "Output Limit Exceeded"
	gjFileError        = "File Error"
	gjNonZeroExit      = "Nonzero Exit Status"
	gjSignalled        = "Signalled"
	gjDangerousSyscall = "Dangerous Syscall"
	gjInternalError    = "Internal Error"
)

// runResult — результат одной программы. Time — процессорное время в
// наносекундах, Memory — пик памяти в байтах; для Signalled ExitStatus —
// номер сигнала.
type runResult struct {
	Status     string            `json:"status"`
	ExitStatus int               `json:"exitStatus"`
	Error      string            `json:"error"`
	Time       uint64            `json:"time"`
	Memory     uint64            `json:"memory"`
	RunTime    uint64            `json:"runTime"`
	Files      map[string]string `json:"files"`
	FileIDs    map[string]string `json:"fileIds"`
}

// client — тонкий HTTP-клиент go-judge.
type client struct {
	baseURL string
	http    *http.Client
}

func newClient(baseURL string) *client {
	// Таймаут с запасом над самым длинным лимитом (сборка Kotlin); сами
	// лимиты держит go-judge.
	return &client{baseURL: baseURL, http: &http.Client{Timeout: 2 * time.Minute}}
}

// run выполняет одну программу через POST /run.
func (c *client) run(ctx context.Context, command cmd) (*runResult, error) {
	body, err := json.Marshal(runRequest{Cmd: []cmd{command}})
	if err != nil {
		return nil, fmt.Errorf("маршалинг запроса go-judge: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/run", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("формирование запроса go-judge: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("запрос к go-judge: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		return nil, fmt.Errorf("go-judge ответил статусом %d: %s", resp.StatusCode, bytes.TrimSpace(msg))
	}
	var results []runResult
	if err := json.NewDecoder(resp.Body).Decode(&results); err != nil {
		return nil, fmt.Errorf("разбор ответа go-judge: %w", err)
	}
	if len(results) != 1 {
		return nil, fmt.Errorf("go-judge вернул %d результатов вместо одного", len(results))
	}
	return &results[0], nil
}

// deleteFile удаляет файл из кэша go-judge. Уже удалённый (404) — не
// ошибка: файл мог истечь сам по -file-timeout.
func (c *client) deleteFile(ctx context.Context, fileID string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, c.baseURL+"/file/"+url.PathEscape(fileID), nil)
	if err != nil {
		return fmt.Errorf("формирование запроса удаления файла go-judge: %w", err)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("удаление файла go-judge: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusNotFound {
		return fmt.Errorf("удаление файла go-judge: статус %d", resp.StatusCode)
	}
	return nil
}

func ptr[T any](v T) *T { return &v }
