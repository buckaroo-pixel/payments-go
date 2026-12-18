// Package port — порт движка проверки кода. Реализация сейчас одна —
// go-judge (adapters/out/gojudge); другой движок — это новая реализация
// порта и строка в module.go, вызывающий код не меняется.
package port

import (
	"context"

	judgedomain "gitlab.devais.tech/ais/stackforge/services/orchestrator/internal/modules/judge/domain"
)

// Judge — движок, который собирает (если нужно), запускает решение на
// одном входе и выносит вердикт в терминах judgedomain.Status.
type Judge interface {
	Submit(ctx context.Context, req judgedomain.SubmitRequest) (*judgedomain.Result, error)
}
