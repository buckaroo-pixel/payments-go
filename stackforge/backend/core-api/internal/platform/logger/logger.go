// Package logger — структурированный логгер процесса на стандартном log/slog.
package logger

import (
	"log/slog"
	"os"
)

// New возвращает JSON-логгер в stdout; component добавляется атрибутом ко
// всем записям (core-api, worker). Логгер ставится глобальным по умолчанию —
// через него же идут и вызовы стандартного log.Printf из глубоких слоёв
// (broker, httpx, ratelimit), которым логгер не передаётся явно.
func New(component string) *slog.Logger {
	l := slog.New(slog.NewJSONHandler(os.Stdout, nil)).With("component", component)
	slog.SetDefault(l)
	return l
}

// Fatal логирует ошибку запуска и завершает процесс с кодом 1 — замена
// log.Fatalf для структурных логов.
func Fatal(l *slog.Logger, msg string, err error) {
	l.Error(msg, "err", err)
	os.Exit(1)
}
