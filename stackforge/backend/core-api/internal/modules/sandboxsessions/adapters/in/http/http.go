// Package http — HTTP-адаптер модуля sandboxsessions.
//
// GET /internal/sandbox-sessions/resolve (auth_request-бридж для
// terminal-proxy) сюда не входит — это композиция auth+users+sandboxsessions
// для одного internal-эндпоинта, живёт в platform/httpserver, как и
// GET /lessons/{id} (см. lessons/http.go).
package http

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	sandboxsessionscommand "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/sandboxsessions/application/command"
	sandboxsessionsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/sandboxsessions/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/httpx"
)

// DTO — то, что уходит наружу студенту. SandboxID не отдаётся: раскрывать
// его браузеру незачем — терминал подключается через terminal-proxy по
// task_id, а тот сам резолвит sandbox_id внутренним запросом к core-api.
type DTO struct {
	ID        int64     `json:"id"`
	TaskID    int64     `json:"task_id"`
	CreatedAt time.Time `json:"created_at"`
}

func NewDTO(s *sandboxsessionsdomain.Session) DTO {
	return DTO{ID: s.ID(), TaskID: s.TaskID(), CreatedAt: s.CreatedAt()}
}

// RegisterRoutes монтирует HTTP-адаптер модуля. rateLimitStart — точечный
// лимит поверх общего per-user: поднятие Docker-контейнера ощутимо дороже
// обычного CRUD.
func RegisterRoutes(r chi.Router, cmd *sandboxsessionscommand.Service, rateLimitStart func(http.Handler) http.Handler) {
	r.With(rateLimitStart).Post("/tasks/{id}/sandbox", handleStart(cmd))
	r.Delete("/tasks/{id}/sandbox", handleEnd(cmd))
}

// handleStart поднимает (или переиспользует уже живую) песочницу студента
// для задачи ssh_sandbox. orchestrator не публикует порт наружу — это
// единственный способ для клиента получить свою песочницу.
func handleStart(cmd *sandboxsessionscommand.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		taskID, err := httpx.ParseIDParam(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}

		userID, ok := httpx.RequireCurrentUserID(w, r)
		if !ok {
			return
		}

		sess, err := cmd.Start(r.Context(), userID, taskID)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, NewDTO(sess))
	}
}

func handleEnd(cmd *sandboxsessionscommand.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		taskID, err := httpx.ParseIDParam(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}

		userID, ok := httpx.RequireCurrentUserID(w, r)
		if !ok {
			return
		}

		if err := cmd.End(r.Context(), userID, taskID); err != nil {
			httpx.WriteError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}
