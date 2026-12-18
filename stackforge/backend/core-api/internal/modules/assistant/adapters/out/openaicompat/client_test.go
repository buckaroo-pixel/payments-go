package openaicompat

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	assistantport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/assistant/application/port"
)

// sse собирает тело потока из JSON-чанков.
func sse(chunks ...string) string {
	var b strings.Builder
	for _, c := range chunks {
		b.WriteString("data: " + c + "\n\n")
	}
	b.WriteString("data: [DONE]\n\n")
	return b.String()
}

// Вызов инструмента приходит кусками (имя в первом, аргументы обрывками) —
// клиент собирает его целиком; запрос несёт tools и историю с вызовами.
func TestStreamTurnAssemblesToolCalls(t *testing.T) {
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &got)
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, sse(
			`{"choices":[{"delta":{"content":"Сейчас "}}]}`,
			`{"choices":[{"delta":{"content":"поищу."}}]}`,
			`{"choices":[{"delta":{"tool_calls":[{"index":0,"id":"call_a","function":{"name":"search_tasks","arguments":"{\"q\":"}}]}}]}`,
			`{"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"arguments":"\"рекурсия\"}"}}]}}]}`,
			`{"choices":[{"delta":{"tool_calls":[{"index":1,"function":{"name":"get_my_progress","arguments":"{}"}}]}}]}`,
		))
	}))
	defer srv.Close()

	c := New(srv.URL, "", "m")
	var deltas []string
	res, err := c.StreamTurn(context.Background(), assistantport.CompletionRequest{
		System: "sys",
		Messages: []assistantport.CompletionMessage{
			{Role: "user", Content: "найди"},
			{Role: "assistant", ToolCalls: []assistantport.ToolCall{{ID: "x", Name: "n", Arguments: "{}"}}},
			{Role: assistantport.RoleTool, ToolCallID: "x", Content: "результат"},
		},
		Tools: []assistantport.ToolSpec{{Name: "search_tasks", Description: "d", Parameters: json.RawMessage(`{"type":"object"}`)}},
	}, func(d string) error { deltas = append(deltas, d); return nil })
	if err != nil {
		t.Fatal(err)
	}
	if res.Text != "Сейчас поищу." || len(deltas) != 2 {
		t.Fatalf("текст=%q дельт=%d", res.Text, len(deltas))
	}
	if len(res.ToolCalls) != 2 {
		t.Fatalf("вызовов %d: %+v", len(res.ToolCalls), res.ToolCalls)
	}
	if c0 := res.ToolCalls[0]; c0.ID != "call_a" || c0.Name != "search_tasks" || c0.Arguments != `{"q":"рекурсия"}` {
		t.Fatalf("первый вызов собран неверно: %+v", c0)
	}
	if c1 := res.ToolCalls[1]; c1.ID == "" || c1.Name != "get_my_progress" {
		t.Fatalf("второй вызов (без id от сервера): %+v", c1)
	}

	tools, _ := got["tools"].([]any)
	if len(tools) != 1 {
		t.Fatalf("в запросе tools=%v", got["tools"])
	}
	msgs, _ := got["messages"].([]any)
	if len(msgs) != 4 {
		t.Fatalf("сообщений в запросе %d, ожидали 4 (system + 3)", len(msgs))
	}
	assistantMsg := msgs[2].(map[string]any)
	if calls, _ := assistantMsg["tool_calls"].([]any); len(calls) != 1 {
		t.Fatalf("у ответа ассистента нет tool_calls: %v", assistantMsg)
	}
	if toolMsg := msgs[3].(map[string]any); toolMsg["role"] != "tool" || toolMsg["tool_call_id"] != "x" {
		t.Fatalf("сообщение инструмента: %v", toolMsg)
	}
}

// Обычный текстовый ответ без инструментов — как раньше.
func TestStreamTurnPlainText(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, sse(`{"choices":[{"delta":{"content":"привет"}}]}`))
	}))
	defer srv.Close()
	res, err := New(srv.URL, "", "m").StreamTurn(context.Background(), assistantport.CompletionRequest{
		Messages: []assistantport.CompletionMessage{{Role: "user", Content: "x"}},
	}, func(string) error { return nil })
	if err != nil || res.Text != "привет" || len(res.ToolCalls) != 0 {
		t.Fatalf("res=%+v err=%v", res, err)
	}
}
