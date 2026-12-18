package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/moby/moby/client"

	sandboxmodule "gitlab.devais.tech/ais/stackforge/services/orchestrator/internal/modules/sandbox"
	"gitlab.devais.tech/ais/stackforge/services/orchestrator/internal/platform/composition"
	"gitlab.devais.tech/ais/stackforge/services/orchestrator/internal/platform/config"
	"gitlab.devais.tech/ais/stackforge/services/orchestrator/internal/platform/httpserver"
	"gitlab.devais.tech/ais/stackforge/services/orchestrator/internal/platform/lifecycle"
	"gitlab.devais.tech/ais/stackforge/services/orchestrator/internal/platform/logger"
)

// reapInterval — как часто проверять просроченные песочницы. Сама
// длительность жизни конкретной песочницы — не отсюда, она в TTL,
// переданном при Create (см. sandbox, application/port.Sandbox.Create) и
// хранится меткой на контейнере; этот интервал — только частота проверки,
// фиксированная операционная настройка, а не бизнес-решение, поэтому не в env.
const reapInterval = 5 * time.Minute

func main() {
	log := logger.New("orchestrator")

	cfg, err := config.Load()
	if err != nil {
		logger.Fatal(log, "конфигурация", err)
	}

	dockerCli, err := client.New(client.FromEnv)
	if err != nil {
		logger.Fatal(log, "подключение к Docker", err)
	}
	defer dockerCli.Close()

	svc := composition.Build(cfg, dockerCli)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	reaperDone := make(chan struct{})
	go func() {
		defer close(reaperDone)
		reapLoop(ctx, log, svc.Sandbox)
	}()

	// Таймауты чтения заголовков и простоя заданы (slowloris); ReadTimeout и
	// WriteTimeout намеренно нет: WebSocket терминала и проверка кода живут
	// дольше любого разумного общего лимита, их держат ping/pong и таймауты
	// самих вызовов.
	server := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           withReadiness(httpserver.New(svc), dockerCli),
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    64 << 10,
	}

	serveErr := make(chan error, 1)
	go func() { serveErr <- server.ListenAndServe() }()
	log.Info("orchestrator слушает порт", "port", cfg.Port)

	select {
	case err := <-serveErr:
		logger.Fatal(log, "orchestrator остановлен с ошибкой", err)
	case <-ctx.Done():
	}
	stop() // второй сигнал убьёт процесс сразу

	// Корректная остановка: /readyz отвечает 503, терминалы закрываются кодом
	// 1001 (браузер переподключится), сервер ждёт проверки кода и прочие запросы
	// в работе. Песочницы — контейнеры Docker, они остановку orchestrator
	// переживают (их убирает reaper по TTL после запуска).
	log.Info("получен сигнал остановки", "drain", cfg.ShutdownDrain.String(), "timeout", cfg.ShutdownTimeout.String())
	lifecycle.BeginShutdown()
	time.Sleep(cfg.ShutdownDrain)

	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		log.Error("запросы не завершились вовремя, закрываем принудительно", "err", err)
		_ = server.Close()
	}
	<-reaperDone
	log.Info("orchestrator остановлен")
}

// withReadiness добавляет /readyz: 200, пока процесс принимает трафик и Docker
// отвечает; 503 при остановке или недоступном Docker. /healthz (живость) — в
// роутере, он от Docker не зависит.
func withReadiness(next http.Handler, dockerCli *client.Client) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/readyz" {
			next.ServeHTTP(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		status, body := http.StatusOK, `{"status":"ok"}`
		if lifecycle.Draining() {
			status, body = http.StatusServiceUnavailable, `{"status":"draining"}`
		} else {
			ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
			defer cancel()
			if _, err := dockerCli.Ping(ctx, client.PingOptions{}); err != nil {
				status, body = http.StatusServiceUnavailable, `{"status":"unavailable"}`
			}
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	})
}

// reapLoop уничтожает песочницы с истёкшим TTL — единственная защита от
// утечки контейнеров, если студент просто закрыл вкладку, не завершив
// сессию явно (см. sandbox, application/command.Service.Reap).
func reapLoop(ctx context.Context, log *slog.Logger, sb *sandboxmodule.Module) {
	ticker := time.NewTicker(reapInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		n, err := sb.Command.Reap(ctx)
		if err != nil {
			log.Error("reap песочниц", "err", err)
			continue
		}
		if n > 0 {
			log.Info("reap: уничтожено просроченных песочниц", "count", n)
		}
	}
}
