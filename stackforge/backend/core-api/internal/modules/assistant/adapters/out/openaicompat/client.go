// Package openaicompat — клиент self-hosted движка Stacky (vLLM/Ollama/
// LM Studio и т.п.) через их общий OpenAI-совместимый эндпоинт
// /chat/completions — ожидаемый основной провайдер в проде (своя
// развёрнутая модель, см. CLAUDE.md). Вторая реализация assistantport.LLM,
// см. adapters/out/anthropic для альтернативы (удобна для локальной
// разработки без своего инференса). Без SDK, тот же приём, что у
// adapters/out/anthropic.
package openaicompat

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	assistantport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/assistant/application/port"
)

// maxTokens — потолок длины одного ответа Stacky, см. adapters/out/anthropic.
const maxTokens = 2048

type Client struct {
	baseURL string
	apiKey  string // часто пустой — self-hosted эндпоинты нередко без авторизации
	model   string
	http    *http.Client
}

// Таймауты. Замечено на cloud.ru/GigaChat3 (проде): часть запросов зависает
// ДО заголовков ответа (TLS/соединение не отвечает вовсе, 0 байт), не просто
// "долго генерирует" — удачные вызовы приходят с заголовками сразу, поэтому
// ожидание заголовков короткое и жёсткое: не дождались — сразу повтор (см.
// command.Service). А вот сам поток после заголовков может идти дольше —
// ответ с инструментами и длинным текстом не должен обрываться пятой
// секундой, поэтому общий потолок запроса отдельный и большой.
const (
	responseHeaderTimeout = 5 * time.Second
	requestTimeout        = 90 * time.Second
)

// New — nil, если адрес или модель не заданы: провайдер выключен (ключ
// необязателен — см. поле apiKey выше). Тот же приём, что у
// demorequests/crm.New и adapters/out/anthropic.New.
func New(baseURL, apiKey, model string) *Client {
	if baseURL == "" || model == "" {
		return nil
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.ResponseHeaderTimeout = responseHeaderTimeout
	return &Client{
		baseURL: strings.TrimRight(baseURL, "/"), apiKey: apiKey, model: model,
		http: &http.Client{Timeout: requestTimeout, Transport: transport},
	}
}

var _ assistantport.LLM = (*Client)(nil)

// temperature — низкая: выбор инструмента и аргументов должен быть
// воспроизводимым, а ответ тьютора — по делу, без творчества.
const temperature = 0.2

type chatRequest struct {
	Model       string        `json:"model"`
	Temperature float64       `json:"temperature"`
	Stream      bool          `json:"stream"`
	Messages    []chatMessage `json:"messages"`
	Tools       []chatTool    `json:"tools,omitempty"`
	MaxTokens   int           `json:"max_tokens,omitempty"`
}

// chatMessage — реплика в формате OpenAI. content у ответа с вызовами может
// быть пустым, но поле обязательно присутствует.
type chatMessage struct {
	Role       string         `json:"role"`
	Content    string         `json:"content"`
	ToolCalls  []chatToolCall `json:"tool_calls,omitempty"`
	ToolCallID string         `json:"tool_call_id,omitempty"`
}

type chatToolCall struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

type chatTool struct {
	Type     string `json:"type"`
	Function struct {
		Name        string          `json:"name"`
		Description string          `json:"description"`
		Parameters  json.RawMessage `json:"parameters"`
	} `json:"function"`
}

type chatChunk struct {
	Choices []struct {
		Delta struct {
			Content   string `json:"content"`
			ToolCalls []struct {
				Index    int    `json:"index"`
				ID       string `json:"id"`
				Function struct {
					Name      string `json:"name"`
					Arguments string `json:"arguments"`
				} `json:"function"`
			} `json:"tool_calls"`
		} `json:"delta"`
	} `json:"choices"`
}

func toChatMessages(req assistantport.CompletionRequest) []chatMessage {
	messages := make([]chatMessage, 0, len(req.Messages)+1)
	if req.System != "" {
		messages = append(messages, chatMessage{Role: "system", Content: req.System})
	}
	for _, m := range req.Messages {
		cm := chatMessage{Role: string(m.Role), Content: m.Content, ToolCallID: m.ToolCallID}
		for _, tc := range m.ToolCalls {
			call := chatToolCall{ID: tc.ID, Type: "function"}
			call.Function.Name, call.Function.Arguments = tc.Name, tc.Arguments
			cm.ToolCalls = append(cm.ToolCalls, call)
		}
		messages = append(messages, cm)
	}
	return messages
}

func toChatTools(specs []assistantport.ToolSpec) []chatTool {
	tools := make([]chatTool, len(specs))
	for i, sp := range specs {
		tools[i].Type = "function"
		tools[i].Function.Name = sp.Name
		tools[i].Function.Description = sp.Description
		tools[i].Function.Parameters = sp.Parameters
	}
	return tools
}

func (c *Client) StreamTurn(ctx context.Context, req assistantport.CompletionRequest, onDelta func(string) error) (assistantport.TurnResult, error) {
	var result assistantport.TurnResult
	body, err := json.Marshal(chatRequest{
		Model: c.model, Temperature: temperature, Stream: true, Messages: toChatMessages(req), Tools: toChatTools(req.Tools), MaxTokens: maxTokens,
	})
	if err != nil {
		return result, fmt.Errorf("сборка запроса к self-hosted движку: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return result, fmt.Errorf("запрос к self-hosted движку: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "text/event-stream")
	if c.apiKey != "" {
		httpReq.Header.Set("Authorization", "Bearer "+c.apiKey)
	}

	res, err := c.http.Do(httpReq)
	if err != nil {
		return result, fmt.Errorf("self-hosted движок недоступен: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(io.LimitReader(res.Body, 64*1024))
		return result, fmt.Errorf("self-hosted движок ответил %d: %s", res.StatusCode, snippet(raw))
	}

	var full strings.Builder
	// Вызовы инструментов приходят кусками: id и имя — в первом, аргументы —
	// обрывками JSON в следующих; собираем по index.
	calls := map[int]*assistantport.ToolCall{}
	order := []int{}

	scanner := bufio.NewScanner(res.Body)
	scanner.Buffer(make([]byte, 0, 64*1024), 1<<20)
	for scanner.Scan() {
		data, ok := strings.CutPrefix(scanner.Text(), "data: ")
		if !ok || data == "[DONE]" {
			continue
		}
		var chunk chatChunk
		if err := json.Unmarshal([]byte(data), &chunk); err != nil || len(chunk.Choices) == 0 {
			continue
		}
		delta := chunk.Choices[0].Delta
		for _, tc := range delta.ToolCalls {
			call, exists := calls[tc.Index]
			if !exists {
				call = &assistantport.ToolCall{}
				calls[tc.Index] = call
				order = append(order, tc.Index)
			}
			if tc.ID != "" {
				call.ID = tc.ID
			}
			if tc.Function.Name != "" {
				call.Name = tc.Function.Name
			}
			call.Arguments += tc.Function.Arguments
		}
		if delta.Content == "" {
			continue
		}
		full.WriteString(delta.Content)
		if err := onDelta(delta.Content); err != nil {
			result.Text = full.String()
			return result, fmt.Errorf("клиент отключился: %w", err)
		}
	}
	result.Text = full.String()
	if err := scanner.Err(); err != nil {
		return result, fmt.Errorf("чтение потока self-hosted движка: %w", err)
	}
	for i, idx := range order {
		call := *calls[idx]
		if call.Name == "" {
			continue
		}
		if call.ID == "" {
			// Не все серверы присылают id вызова — без него ответ инструмента
			// не привязать, поэтому выдаём свой.
			call.ID = fmt.Sprintf("call_%d", i)
		}
		result.ToolCalls = append(result.ToolCalls, call)
	}
	return result, nil
}

func snippet(raw []byte) string {
	s := strings.TrimSpace(string(raw))
	if r := []rune(s); len(r) > 300 {
		s = string(r[:300]) + "…"
	}
	return s
}
