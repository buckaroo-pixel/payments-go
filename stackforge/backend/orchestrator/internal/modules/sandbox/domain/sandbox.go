// Package domain — типы песочницы для SSH-задач (курс DevOps): состояние и
// результат выполнения команды. Сам жизненный цикл (порт Sandbox) — в
// application/port, реализация — в adapters/out/docker.
package domain

import "time"

type Status string

const (
	StatusRunning Status = "running"
	StatusStopped Status = "stopped"
)

// Info — состояние песочницы.
type Info struct {
	ID        string    `json:"id"`
	Status    Status    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
}

// ExecResult — результат выполнения команды в песочнице. ExitCode нужен
// чекер-скриптам DevOps-задач: 0 = проверка пройдена, иначе — провалена.
type ExecResult struct {
	Output   string `json:"output"`
	ExitCode int    `json:"exit_code"`
}
