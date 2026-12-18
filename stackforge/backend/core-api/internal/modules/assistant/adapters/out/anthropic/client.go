// Package anthropic — клиент Messages API Anthropic (Claude), одна из двух
// реализаций assistantport.LLM (вторая — adapters/out/openaicompat для
// self-hosted движка). Без SDK — тот же приём, что у demorequests/crm и
// orchestrator/judge/gojudge: тонкий клиент над net/http, явный таймаут,
// SSE разбирается вручную (CLAUDE.md, "Конвенции": не тянуть зависимость
// без конкретной причины).
package anthropic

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

const apiURL = "https://api.anthropic.com/v1/messages"

// maxTokens — потолок длины одного ответа Stacky; тьюторский чат не нужно
// отпускать на полный контекст модели.
const maxTokens = 2048

type Client struct {
	url    string
	apiKey string
	model  string
	http   *http.Client
}

// Таймауты — см. adapters/out/openaicompat: ожидание заголовков короткое и
// жёсткое (зависание до заголовков лечит повтор в command.Service), весь
// поток — с большим потолком, чтобы ответ с инструментами не обрывался.
const (
	responseHeaderTimeout = 5 * time.Second
	requestTimeout        = 90 * time.Second
)

// New — nil, если ключ или модель не заданы: провайдер выключен,
// command.Service.SendMessage трактует это как ErrLLMNotConfigured, не как
// ошибку запуска (тот же приём, что у demorequests/crm.New).
func New(apiKey, model string) *Client {
	if apiKey == "" || model == "" {
		return nil
	}
	return newClient(apiURL, apiKey, model)
}

func newClient(url, apiKey, model string) *Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.ResponseHeaderTimeout = responseHeaderTimeout
	return &Client{url: url, apiKey: apiKey, model: model, http: &http.Client{Timeout: requestTimeout, Transport: transport}}
}

var _ assistantport.LLM = (*Client)(nil)

type messagesRequest struct {
	Model     string           `json:"model"`
	MaxTokens int              `json:"max_tokens"`
	System    string           `json:"system,omitempty"`
	Stream    bool             `json:"stream"`
	Messages  []messageRequest `json:"messages"`
	Tools     []toolRequest    `json:"tools,omitempty"`
}

// messageRequest.Content — строка (обычная реплика) или список блоков
// (вызовы инструментов и их результаты).
type messageRequest struct {
	Role    string `json:"role"`
	Content any    `json:"content"`
}

type contentBlock struct {
	Type      string          `json:"type"`
	Text      string          `json:"text,omitempty"`
	ID        string          `json:"id,omitempty"`
	Name      string          `json:"name,omitempty"`
	Input     json.RawMessage `json:"input,omitempty"`
	ToolUseID string          `json:"tool_use_id,omitempty"`
	Content   string          `json:"content,omitempty"`
}

type toolRequest struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	InputSchema json.RawMessage `json:"input_schema"`
}

// toMessages переводит историю хода в формат Anthropic: вызовы инструментов —
// блоки tool_use в ответе ассистента, их результаты — блоки tool_result в
// следующем сообщении пользователя (подряд идущие результаты — одним
// сообщением: роли обязаны чередоваться).
func toMessages(in []assistantport.CompletionMessage) []messageRequest {
	out := make([]messageRequest, 0, len(in))
	for _, m := range in {
		switch {
		case m.Role == assistantport.RoleTool:
			block := contentBlock{Type: "tool_result", ToolUseID: m.ToolCallID, Content: m.Content}
			if last := len(out) - 1; last >= 0 && out[last].Role == "user" {
				if blocks, ok := out[last].Content.([]contentBlock); ok && len(blocks) > 0 && blocks[0].Type == "tool_result" {
					out[last].Content = append(blocks, block)
					continue
				}
			}
			out = append(out, messageRequest{Role: "user", Content: []contentBlock{block}})
		case len(m.ToolCalls) > 0:
			var blocks []contentBlock
			if m.Content != "" {
				blocks = append(blocks, contentBlock{Type: "text", Text: m.Content})
			}
			for _, tc := range m.ToolCalls {
				input := json.RawMessage(tc.Arguments)
				if !json.Valid(input) || len(input) == 0 {
					input = json.RawMessage("{}")
				}
				blocks = append(blocks, contentBlock{Type: "tool_use", ID: tc.ID, Name: tc.Name, Input: input})
			}
			out = append(out, messageRequest{Role: "assistant", Content: blocks})
		default:
			out = append(out, messageRequest{Role: string(m.Role), Content: m.Content})
		}
	}
	return out
}

// sseEvent — события потока, нужные для текста и вызовов инструментов
// (content_block_start/delta); остальные (message_start/message_delta/
// message_stop) пропускаются.
type sseEvent struct {
	Type         string `json:"type"`
	Index        int    `json:"index"`
	ContentBlock struct {
		Type string `json:"type"`
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"content_block"`
	Delta struct {
		Type        string `json:"type"`
		Text        string `json:"text"`
		PartialJSON string `json:"partial_json"`
	} `json:"delta"`
}

func (c *Client) StreamTurn(ctx context.Context, req assistantport.CompletionRequest, onDelta func(string) error) (assistantport.TurnResult, error) {
	var result assistantport.TurnResult
	tools := make([]toolRequest, len(req.Tools))
	for i, sp := range req.Tools {
		tools[i] = toolRequest{Name: sp.Name, Description: sp.Description, InputSchema: sp.Parameters}
	}
	body, err := json.Marshal(messagesRequest{
		Model: c.model, MaxTokens: maxTokens, System: req.System, Stream: true, Messages: toMessages(req.Messages), Tools: tools,
	})
	if err != nil {
		return result, fmt.Errorf("сборка запроса в Anthropic: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.url, bytes.NewReader(body))
	if err != nil {
		return result, fmt.Errorf("запрос в Anthropic: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("x-api-key", c.apiKey)
	httpReq.Header.Set("anthropic-version", "2023-06-01")
	httpReq.Header.Set("Accept", "text/event-stream")

	res, err := c.http.Do(httpReq)
	if err != nil {
		return result, fmt.Errorf("Anthropic недоступна: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(io.LimitReader(res.Body, 64*1024))
		return result, fmt.Errorf("Anthropic ответила %d: %s", res.StatusCode, snippet(raw))
	}

	var full strings.Builder
	// Блок tool_use начинается с id и имени, аргументы приходят кусками
	// partial_json — собираем по индексу блока.
	calls := map[int]*assistantport.ToolCall{}
	order := []int{}

	scanner := bufio.NewScanner(res.Body)
	scanner.Buffer(make([]byte, 0, 64*1024), 1<<20)
	for scanner.Scan() {
		data, ok := strings.CutPrefix(scanner.Text(), "data: ")
		if !ok {
			continue
		}
		var evt sseEvent
		if err := json.Unmarshal([]byte(data), &evt); err != nil {
			continue
		}
		switch {
		case evt.Type == "content_block_start" && evt.ContentBlock.Type == "tool_use":
			calls[evt.Index] = &assistantport.ToolCall{ID: evt.ContentBlock.ID, Name: evt.ContentBlock.Name}
			order = append(order, evt.Index)
		case evt.Type == "content_block_delta" && evt.Delta.Type == "input_json_delta":
			if call, ok := calls[evt.Index]; ok {
				call.Arguments += evt.Delta.PartialJSON
			}
		case evt.Type == "content_block_delta" && evt.Delta.Type == "text_delta" && evt.Delta.Text != "":
			full.WriteString(evt.Delta.Text)
			if err := onDelta(evt.Delta.Text); err != nil {
				result.Text = full.String()
				return result, fmt.Errorf("клиент отключился: %w", err)
			}
		}
	}
	result.Text = full.String()
	if err := scanner.Err(); err != nil {
		return result, fmt.Errorf("чтение потока Anthropic: %w", err)
	}
	for _, idx := range order {
		call := *calls[idx]
		if call.Arguments == "" {
			call.Arguments = "{}"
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
