package anthropic

import (
	"context"
	"os"
	"strings"
	"testing"

	assistantport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/assistant/application/port"
)

// Живая проверка на настоящем Claude API (в CI пропускается — нет ключа):
//
//	ANTHROPIC_TEST=1 ANTHROPIC_API_KEY=... [ANTHROPIC_MODEL=...] go test ./internal/modules/assistant/adapters/out/anthropic/
func TestStreamCompletionLive(t *testing.T) {
	if os.Getenv("ANTHROPIC_TEST") != "1" {
		t.Skip("ANTHROPIC_TEST не задан — пропускаем живой тест Anthropic")
	}
	model := os.Getenv("ANTHROPIC_MODEL")
	if model == "" {
		model = "claude-sonnet-5"
	}
	c := New(os.Getenv("ANTHROPIC_API_KEY"), model)
	if c == nil {
		t.Fatal("ANTHROPIC_API_KEY не задан")
	}

	var deltas []string
	res, err := c.StreamTurn(context.Background(), assistantport.CompletionRequest{
		System:   "Отвечай ровно одним словом, без пунктуации.",
		Messages: []assistantport.CompletionMessage{{Role: "user", Content: "Скажи слово: тест"}},
	}, func(d string) error {
		deltas = append(deltas, d)
		return nil
	})
	if err != nil {
		t.Fatalf("StreamTurn: %v", err)
	}
	if strings.TrimSpace(res.Text) == "" {
		t.Fatal("пустой ответ")
	}
	if len(deltas) == 0 {
		t.Fatal("onDelta не был вызван ни разу")
	}
}
