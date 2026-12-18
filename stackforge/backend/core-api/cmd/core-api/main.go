package main

import (
	"context"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/auth"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/composition"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/config"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/httpserver"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/lifecycle"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/logger"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/ratelimit"
)

// cmd/core-api — чистый композиционный корень HTTP-сервера. Не подключается
// к RabbitMQ вообще: паблишер доменных событий (platform/event) пишет
// только в Postgres, в той же транзакции, что и агрегат; реальная
// публикация в RabbitMQ (релей из outbox) и все консьюмеры — забота
// cmd/worker.
func main() {
	log := logger.New("core-api")

	cfg, err := config.Load()
	if err != nil {
		logger.Fatal(log, "конфигурация", err)
	}
	if cfg.JWTSigningSecret == "" {
		log.Error("переменная окружения JWT_SIGNING_SECRET обязательна")
		os.Exit(1)
	}
	if len(cfg.JWTSigningSecret) < auth.MinSecretLength {
		log.Error("JWT_SIGNING_SECRET слишком короткий для HS256", "min_bytes", auth.MinSecretLength, "hint", "openssl rand -hex 32")
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		logger.Fatal(log, "подключение к базе", err)
	}
	defer pool.Close()

	redisOpts, err := redis.ParseURL(cfg.RedisURL)
	if err != nil {
		logger.Fatal(log, "разбор REDIS_URL", err)
	}
	redisClient := redis.NewClient(redisOpts)
	defer redisClient.Close()
	if err := redisClient.Ping(ctx).Err(); err != nil {
		logger.Fatal(log, "подключение к redis", err)
	}

	// Свой auth (без внешнего IdP) — один секрет на подпись и проверку
	// access-токенов, Redis тот же, что и везде под сессии/кэш, под
	// refresh-токены отдельной инфраструктуры не заводим.
	authSvc := auth.NewService(cfg.JWTSigningSecret, redisClient)
	limiter := ratelimit.NewLimiter(redisClient)

	svc := composition.Build(cfg, pool, redisClient)
	router := httpserver.New(svc, authSvc, limiter)

	// Таймауты явно заданы, а не дефолтные (безлимитные у http.Server) —
	// без них медленный/зависший клиент держит соединение и горутину сколько
	// угодно (slowloris и подобное). WriteTimeout с запасом: SubmitCode может
	// последовательно гонять решение через orchestrator по каждому тест-кейсу
	// (до 30с на вызов).
	server := &http.Server{
		Addr:              ":" + cfg.CoreAPIPort,
		Handler:           withReadiness(router, pool, redisClient),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      120 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    64 << 10,
	}

	serveErr := make(chan error, 1)
	go func() { serveErr <- server.ListenAndServe() }()
	log.Info("core-api слушает порт", "port", cfg.CoreAPIPort)

	select {
	case err := <-serveErr:
		logger.Fatal(log, "core-api остановлен с ошибкой", err)
	case <-ctx.Done():
	}
	stop() // второй сигнал убьёт процесс сразу, не дожидаясь корректной остановки

	// Корректная остановка: сначала /readyz отвечает 503 и открытые SSE-потоки
	// закрываются (балансировщик успевает вывести экземпляр), затем сервер
	// перестаёт принимать соединения и ждёт запросы в работе.
	log.Info("получен сигнал остановки", "drain", cfg.ShutdownDrain.String(), "timeout", cfg.ShutdownTimeout.String())
	lifecycle.BeginShutdown()
	time.Sleep(cfg.ShutdownDrain)

	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		log.Error("запросы не завершились вовремя, закрываем принудительно", "err", err)
		_ = server.Close()
	}
	log.Info("core-api остановлен")
}

// withReadiness добавляет /readyz: 200, пока процесс принимает трафик и ему
// доступны Postgres и Redis; 503 при остановке или недоступной зависимости.
// /healthz (живость) остаётся в роутере: он не зависит от внешних сервисов,
// чтобы их сбой не приводил к перезапуску самого процесса.
func withReadiness(next http.Handler, pool *pgxpool.Pool, redisClient *redis.Client) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/readyz" {
			next.ServeHTTP(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		status, body := http.StatusOK, `{"status":"ok"}`
		switch {
		case lifecycle.Draining():
			status, body = http.StatusServiceUnavailable, `{"status":"draining"}`
		default:
			ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
			defer cancel()
			if pool.Ping(ctx) != nil || redisClient.Ping(ctx).Err() != nil {
				status, body = http.StatusServiceUnavailable, `{"status":"unavailable"}`
			}
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	})
}
