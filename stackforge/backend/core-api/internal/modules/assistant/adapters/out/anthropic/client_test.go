package anthropic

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

func sse(events ...string) string {
	var b strings.Builder
	for _, e := range events {
		b.WriteString("event: x\ndata: " + e + "\n\n")
	}
	return b.String()
}

// tool_use собирается из start + input_json_delta; в запросе результаты
// инструментов идут одним сообщением пользователя блоками tool_result.
func TestStreamTurnToolUse(t *testing.T) {
	var got struct {
		Tools    []map[string]any `json:"tools"`
		Messages []struct {
			Role    string          `json:"role"`
			Content json.RawMessage `json:"content"`
		} `json:"messages"`
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &got)
		io.WriteString(w, sse(
			`{"type":"content_block_start","index":0,"content_block":{"type":"text"}}`,
			`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"Ищу."}}`,
			`{"type":"content_block_start","index":1,"content_block":{"type":"tool_use","id":"tu_1","name":"search_tasks"}}`,
			`{"type":"content_block_delta","index":1,"delta":{"type":"input_json_delta","partial_json":"{\"q\":"}}`,
			`{"type":"content_block_delta","index":1,"delta":{"type":"input_json_delta","partial_json":"\"рекурсия\"}"}}`,
			`{"type":"content_block_start","index":2,"content_block":{"type":"tool_use","id":"tu_2","name":"get_my_progress"}}`,
			`{"type":"message_stop"}`,
		))
	}))
	defer srv.Close()

	c := newClient(srv.URL, "k", "m")
	res, err := c.StreamTurn(context.Background(), assistantport.CompletionRequest{
		Messages: []assistantport.CompletionMessage{
			{Role: "user", Content: "найди"},
			{Role: "assistant", Content: "ищу", ToolCalls: []assistantport.ToolCall{{ID: "a", Name: "n", Arguments: "{}"}, {ID: "b", Name: "n2", Arguments: ""}}},
			{Role: assistantport.RoleTool, ToolCallID: "a", Content: "r1"},
			{Role: assistantport.RoleTool, ToolCallID: "b", Content: "r2"},
		},
		Tools: []assistantport.ToolSpec{{Name: "search_tasks", Description: "d", Parameters: json.RawMessage(`{"type":"object"}`)}},
	}, func(string) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	if res.Text != "Ищу." || len(res.ToolCalls) != 2 {
		t.Fatalf("res=%+v", res)
	}
	if c0 := res.ToolCalls[0]; c0.ID != "tu_1" || c0.Name != "search_tasks" || c0.Arguments != `{"q":"рекурсия"}` {
		t.Fatalf("первый вызов: %+v", c0)
	}
	if res.ToolCalls[1].Arguments != "{}" {
		t.Fatalf("вызов без аргументов должен получить {}: %+v", res.ToolCalls[1])
	}
	if len(got.Tools) != 1 || got.Tools[0]["input_schema"] == nil {
		t.Fatalf("tools в запросе: %v", got.Tools)
	}
	// user, assistant(text+2 tool_use), user(2 tool_result)
	if len(got.Messages) != 3 {
		t.Fatalf("сообщений %d, ожидали 3 (результаты одним сообщением)", len(got.Messages))
	}
	if got.Messages[2].Role != "user" || strings.Count(string(got.Messages[2].Content), `"tool_result"`) != 2 {
		t.Fatalf("результаты инструментов: %s", got.Messages[2].Content)
	}
	if strings.Count(string(got.Messages[1].Content), `"tool_use"`) != 2 {
		t.Fatalf("вызовы ассистента: %s", got.Messages[1].Content)
	}
}
