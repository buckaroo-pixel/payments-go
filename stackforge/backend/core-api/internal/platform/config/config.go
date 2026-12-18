// Package config — единая точка чтения конфигурации из переменных окружения
// (12-factor): типизированные значения вместо разбросанных os.Getenv.
package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"time"

	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/mailer"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/payments"
)

// Config — конфигурация процесса core-api. Не каждому бинарнику нужны все
// поля: core-api не использует RabbitMQURL, worker — JWTSigningSecret, поэтому
// Load проверяет только общеобязательные, а бинарно-специфичные проверяет
// сам cmd/.
type Config struct {
	DatabaseURL     string
	RedisURL        string
	OrchestratorURL string

	RabbitMQURL      string
	JWTSigningSecret string

	CoreAPIPort  string
	WebPublicURL string

	// CRM — WayCRM для заявок на демо (POST /api/v1/leads). Пустые —
	// отправка выключена, заявки только хранятся у нас.
	CRMURL    string
	CRMAPIKey string

	// Assistant — движок Stacky (тьютор платформы), выбор явным
	// AssistantLLMProvider ("anthropic"|"openaicompat"), не по присутствию
	// переменных: оба провайдера могут быть сконфигурированы одновременно
	// (ключ Anthropic — для разработки, self-hosted — для прода). Пустой/
	// нераспознанный провайдер — Stacky отвечает "ассистент недоступен",
	// не ошибка запуска.
	AssistantLLMProvider        string
	AssistantAnthropicAPIKey    string
	AssistantAnthropicModel     string
	AssistantOpenAICompatURL    string
	AssistantOpenAICompatAPIKey string
	AssistantOpenAICompatModel  string

	// ShutdownDrain — сколько после SIGTERM сервис ещё живёт, отвечая 503 на
	// /readyz, чтобы балансировщик успел вывести его из ротации; ShutdownTimeout —
	// сколько ждать завершения запросов в работе (SHUTDOWN_DRAIN, SHUTDOWN_TIMEOUT,
	// формат time.ParseDuration: "5s", "1m").
	ShutdownDrain   time.Duration
	ShutdownTimeout time.Duration

	// SandboxDefaultTTL — платформенный дефолт TTL песочницы; задача может
	// переопределить его своим sandbox_ttl_minutes.
	SandboxDefaultTTL time.Duration

	// Payments — приём оплаты платформенных курсов; пустой Provider означает
	// «оплата не подключена» (валидное состояние: платный курс открывает админ).
	Payments payments.Config

	// SMTP — пустой Host означает "SMTP не подключён" (mailer.ErrNotConfigured),
	// это валидное состояние, а не ошибка запуска.
	SMTP mailer.Config
}

// Load читает окружение; ошибка — отсутствует общеобязательная переменная или
// невалиден числовой параметр.
func Load() (*Config, error) {
	c := &Config{
		DatabaseURL:                 os.Getenv("DATABASE_URL"),
		RedisURL:                    os.Getenv("REDIS_URL"),
		OrchestratorURL:             os.Getenv("ORCHESTRATOR_URL"),
		RabbitMQURL:                 os.Getenv("RABBITMQ_URL"),
		JWTSigningSecret:            os.Getenv("JWT_SIGNING_SECRET"),
		CoreAPIPort:                 os.Getenv("CORE_API_PORT"),
		WebPublicURL:                os.Getenv("WEB_PUBLIC_URL"),
		CRMURL:                      os.Getenv("CRM_URL"),
		CRMAPIKey:                   os.Getenv("CRM_API_KEY"),
		AssistantLLMProvider:        os.Getenv("ASSISTANT_LLM_PROVIDER"),
		AssistantAnthropicAPIKey:    os.Getenv("ANTHROPIC_API_KEY"),
		AssistantAnthropicModel:     os.Getenv("ANTHROPIC_MODEL"),
		AssistantOpenAICompatURL:    os.Getenv("OPENAICOMPAT_URL"),
		AssistantOpenAICompatAPIKey: os.Getenv("OPENAICOMPAT_API_KEY"),
		AssistantOpenAICompatModel:  os.Getenv("OPENAICOMPAT_MODEL"),
		Payments: payments.Config{
			Provider:      os.Getenv("PAYMENT_PROVIDER"),
			APIURL:        os.Getenv("PAYMENT_API_URL"),
			ShopID:        os.Getenv("PAYMENT_SHOP_ID"),
			SecretKey:     os.Getenv("PAYMENT_SECRET_KEY"),
			WebhookSecret: os.Getenv("PAYMENT_WEBHOOK_SECRET"),
		},
		SMTP: mailer.Config{
			Host:     os.Getenv("SMTP_HOST"),
			Port:     os.Getenv("SMTP_PORT"),
			Username: os.Getenv("SMTP_USERNAME"),
			Password: os.Getenv("SMTP_PASSWORD"),
			From:     os.Getenv("SMTP_FROM"),
		},
	}
	if c.CoreAPIPort == "" {
		c.CoreAPIPort = "8080"
	}

	var errs []error
	for name, val := range map[string]string{
		"DATABASE_URL":     c.DatabaseURL,
		"REDIS_URL":        c.RedisURL,
		"ORCHESTRATOR_URL": c.OrchestratorURL,
	} {
		if val == "" {
			errs = append(errs, fmt.Errorf("переменная окружения %s обязательна", name))
		}
	}

	if err := payments.ValidateConfig(c.Payments); err != nil {
		errs = append(errs, err)
	}

	ttl, err := minutesOrDefault("SANDBOX_DEFAULT_TTL_MINUTES", 120*time.Minute)
	if err != nil {
		errs = append(errs, err)
	}
	c.SandboxDefaultTTL = ttl

	if c.ShutdownDrain, err = durationOrDefault("SHUTDOWN_DRAIN", 3*time.Second); err != nil {
		errs = append(errs, err)
	}
	if c.ShutdownTimeout, err = durationOrDefault("SHUTDOWN_TIMEOUT", 30*time.Second); err != nil {
		errs = append(errs, err)
	}

	return c, errors.Join(errs...)
}

func minutesOrDefault(key string, def time.Duration) (time.Duration, error) {
	v := os.Getenv(key)
	if v == "" {
		return def, nil
	}
	minutes, err := strconv.Atoi(v)
	if err != nil || minutes <= 0 {
		return 0, fmt.Errorf("переменная окружения %s должна быть положительным числом минут", key)
	}
	return time.Duration(minutes) * time.Minute, nil
}

// durationOrDefault читает длительность в формате time.ParseDuration ("5s");
// ноль допустим (SHUTDOWN_DRAIN=0 — без паузы), отрицательное — нет.
func durationOrDefault(key string, def time.Duration) (time.Duration, error) {
	v := os.Getenv(key)
	if v == "" {
		return def, nil
	}
	d, err := time.ParseDuration(v)
	if err != nil || d < 0 {
		return 0, fmt.Errorf("переменная окружения %s должна быть длительностью вида 5s или 1m", key)
	}
	return d, nil
}
