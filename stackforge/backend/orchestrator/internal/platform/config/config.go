// Package config — единая точка чтения конфигурации из переменных окружения
// (12-factor): типизированные значения вместо разбросанных os.Getenv.
package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"time"
)

// Config — конфигурация процесса orchestrator.
type Config struct {
	Port string

	// SandboxNetwork — отдельная docker-сеть песочниц, НЕ сеть стека: из
	// шелла студента не должно быть видно Postgres/Redis/core-api. Создаётся
	// orchestrator'ом при первой песочнице, если её нет.
	SandboxNetwork string

	// SandboxImage — образ песочницы SSH-задач (SANDBOX_IMAGE, по умолчанию
	// stackforge/sandbox:latest — его собирает сервис sandbox-image в compose).
	SandboxImage string

	// GoJudgeURL — адрес go-judge, движка проверки кода.
	GoJudgeURL string

	// ShutdownDrain и ShutdownTimeout — пауза с 503 на /readyz перед остановкой
	// и ожидание запросов в работе (SHUTDOWN_DRAIN, SHUTDOWN_TIMEOUT, "5s", "1m").
	ShutdownDrain   time.Duration
	ShutdownTimeout time.Duration

	// Лимиты одной песочницы: память (МБ), доля CPU, число процессов.
	SandboxMemoryMB int64
	SandboxCPUs     float64
	SandboxPids     int64
}

// Load читает окружение; ошибка — отсутствует обязательная переменная.
func Load() (*Config, error) {
	c := &Config{
		Port:           os.Getenv("ORCHESTRATOR_PORT"),
		SandboxNetwork: os.Getenv("SANDBOX_NETWORK"),
		GoJudgeURL:     os.Getenv("GOJUDGE_URL"),
		SandboxImage:   os.Getenv("SANDBOX_IMAGE"),
	}
	if c.SandboxImage == "" {
		c.SandboxImage = "stackforge/sandbox:latest"
	}
	if c.Port == "" {
		c.Port = "8081"
	}

	var errs []error
	var err error
	if c.SandboxMemoryMB, err = intEnv("SANDBOX_MEMORY_MB", 512); err != nil {
		errs = append(errs, err)
	}
	if c.SandboxPids, err = intEnv("SANDBOX_PIDS", 256); err != nil {
		errs = append(errs, err)
	}
	if c.SandboxCPUs, err = floatEnv("SANDBOX_CPUS", 1); err != nil {
		errs = append(errs, err)
	}
	if c.ShutdownDrain, err = durationEnv("SHUTDOWN_DRAIN", 3*time.Second); err != nil {
		errs = append(errs, err)
	}
	if c.ShutdownTimeout, err = durationEnv("SHUTDOWN_TIMEOUT", 30*time.Second); err != nil {
		errs = append(errs, err)
	}
	required := map[string]string{
		"SANDBOX_NETWORK": c.SandboxNetwork,
		"GOJUDGE_URL":     c.GoJudgeURL,
	}
	for name, val := range required {
		if val == "" {
			errs = append(errs, fmt.Errorf("переменная окружения %s обязательна", name))
		}
	}
	return c, errors.Join(errs...)
}

// intEnv — положительное целое из окружения или значение по умолчанию.
func intEnv(name string, def int64) (int64, error) {
	raw := os.Getenv(name)
	if raw == "" {
		return def, nil
	}
	v, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || v <= 0 {
		return 0, fmt.Errorf("переменная окружения %s должна быть положительным целым, получено %q", name, raw)
	}
	return v, nil
}

// floatEnv — положительное число из окружения или значение по умолчанию.
func floatEnv(name string, def float64) (float64, error) {
	raw := os.Getenv(name)
	if raw == "" {
		return def, nil
	}
	v, err := strconv.ParseFloat(raw, 64)
	if err != nil || v <= 0 {
		return 0, fmt.Errorf("переменная окружения %s должна быть положительным числом, получено %q", name, raw)
	}
	return v, nil
}

// durationEnv — длительность вида "5s"/"1m" из окружения или значение по умолчанию.
func durationEnv(name string, def time.Duration) (time.Duration, error) {
	raw := os.Getenv(name)
	if raw == "" {
		return def, nil
	}
	d, err := time.ParseDuration(raw)
	if err != nil || d < 0 {
		return 0, fmt.Errorf("переменная окружения %s должна быть длительностью вида 5s или 1m, получено %q", name, raw)
	}
	return d, nil
}
