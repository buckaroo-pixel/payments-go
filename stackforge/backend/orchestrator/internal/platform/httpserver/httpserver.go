// Package httpserver — тонкий композиционный роутер orchestrator: общие
// миддлвари, health-check и вызовы RegisterRoutes каждого модуля.
package httpserver

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"gitlab.devais.tech/ais/stackforge/services/orchestrator/internal/platform/composition"
	"gitlab.devais.tech/ais/stackforge/services/orchestrator/internal/platform/httpx"
)

// New собирает HTTP-роутер поверх готовых модулей (см. platform/composition).
// Вызывается только core-api по внутренней сети (см. docker-compose) —
// собственной проверки JWT здесь нет, доверенный внутренний сервис.
func New(svc *composition.Services) http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)

	r.Get("/healthz", handleHealth)

	svc.Sandbox.RegisterRoutes(r)
	svc.Judge.RegisterRoutes(r)

	return r
}

func handleHealth(w http.ResponseWriter, r *http.Request) {
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
