package openaicompat

import (
	"context"
	"os"
	"strings"
	"testing"

	assistantport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/assistant/application/port"
)

// Живая проверка на поднятом self-hosted движке (vLLM/Ollama/аналог, в CI
// пропускается — нет запущенного инференса):
//
//	OPENAICOMPAT_TEST=1 OPENAICOMPAT_URL=http://127.0.0.1:11434/v1 OPENAICOMPAT_MODEL=... \
//	  go test ./internal/modules/assistant/adapters/out/openaicompat/
func TestStreamCompletionLive(t *testing.T) {
	if os.Getenv("OPENAICOMPAT_TEST") != "1" {
		t.Skip("OPENAICOMPAT_TEST не задан — пропускаем живой тест self-hosted движка")
	}
	c := New(os.Getenv("OPENAICOMPAT_URL"), os.Getenv("OPENAICOMPAT_API_KEY"), os.Getenv("OPENAICOMPAT_MODEL"))
	if c == nil {
		t.Fatal("OPENAICOMPAT_URL/OPENAICOMPAT_MODEL не заданы")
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
