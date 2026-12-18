// Package http — HTTP-адаптер Stacky: CRUD тредов и история сообщений —
// только свои, без ролевого гейта (тьютор доступен всем ролям). Потоковая
// отправка сообщения — в stream.go.
package http

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	assistantcommand "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/assistant/application/command"
	assistantquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/assistant/application/query"
	assistantdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/assistant/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/pagination"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/httpx"
)

type threadDTO struct {
	ID        int64     `json:"id"`
	Title     string    `json:"title"`
	Pinned    bool      `json:"pinned"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func newThreadDTO(t *assistantdomain.Thread) threadDTO {
	return threadDTO{ID: t.ID(), Title: t.Title(), Pinned: t.Pinned(), CreatedAt: t.CreatedAt(), UpdatedAt: t.UpdatedAt()}
}

type cardDTO struct {
	Kind  string `json:"kind"`
	ID    int64  `json:"id"`
	Title string `json:"title"`
	Meta  string `json:"meta"`
	Href  string `json:"href"`
}

// stepDTO — шаг работы агента: вызов инструмента с итогом и найденными
// карточками. Коллекции — всегда массив, не null.
type stepDTO struct {
	ID      string    `json:"id"`
	Name    string    `json:"name"`
	Label   string    `json:"label"`
	Status  string    `json:"status"`
	Summary string    `json:"summary"`
	Cards   []cardDTO `json:"cards"`
}

func newStepDTO(s assistantdomain.Step) stepDTO {
	cards := make([]cardDTO, len(s.Cards))
	for i, c := range s.Cards {
		cards[i] = cardDTO{Kind: c.Kind, ID: c.ID, Title: c.Title, Meta: c.Meta, Href: c.Href}
	}
	return stepDTO{ID: s.ID, Name: s.Name, Label: s.Label, Status: string(s.Status), Summary: s.Summary, Cards: cards}
}

type messageDTO struct {
	ID        int64     `json:"id"`
	Role      string    `json:"role"`
	Content   string    `json:"content"`
	Steps     []stepDTO `json:"steps"`
	CreatedAt time.Time `json:"created_at"`
}

func newMessageDTO(m *assistantdomain.Message) messageDTO {
	steps := make([]stepDTO, len(m.Steps()))
	for i, s := range m.Steps() {
		steps[i] = newStepDTO(s)
	}
	return messageDTO{ID: m.ID(), Role: string(m.Role()), Content: m.Content(), Steps: steps, CreatedAt: m.CreatedAt()}
}

// RegisterRoutes — sendLimit оборачивает только POST .../messages (вызов
// LLM стоит реальных денег/ресурсов сервера), тот же приём, что у
// svc.SandboxSessions/svc.Submissions в httpserver.go.
func RegisterRoutes(r chi.Router, cmd *assistantcommand.Service, qry *assistantquery.Service, sendLimit func(http.Handler) http.Handler) {
	r.Get("/assistant/suggestions", handleSuggestions(qry))
	r.Get("/assistant/threads", handleListThreads(qry))
	r.Post("/assistant/threads", handleCreateThread(cmd))
	r.Patch("/assistant/threads/{id}", handleRenameThread(cmd))
	r.Put("/assistant/threads/{id}/pin", handlePinThread(cmd))
	r.Delete("/assistant/threads/{id}", handleDeleteThread(cmd))
	r.Post("/assistant/threads/delete", handleDeleteThreads(cmd))
	r.Put("/assistant/threads/pin", handlePinThreads(cmd))
	r.Get("/assistant/threads/{id}/messages", handleListMessages(qry))
	r.With(sendLimit).Post("/assistant/threads/{id}/messages", handleSendMessage(cmd))
}

// handleSuggestions — подсказки-вопросы для пустого экрана (?limit=, по
// умолчанию 4). Коллекция всегда массив, не null.
func handleSuggestions(qry *assistantquery.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, ok := httpx.RequireCurrentUserID(w, r); !ok {
			return
		}
		limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
		items, err := qry.Suggestions(r.Context(), limit)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, map[string][]string{"items": items})
	}
}

func handleListThreads(qry *assistantquery.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, ok := httpx.RequireCurrentUserID(w, r)
		if !ok {
			return
		}
		params := pagination.ParseParams(r)
		list, total, err := qry.ListThreads(r.Context(), userID, params.Limit, params.Cursor)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		dtos := make([]threadDTO, len(list))
		for i, t := range list {
			dtos[i] = newThreadDTO(t)
		}
		page := pagination.NewPage(dtos, params, total)
		if len(dtos) == params.Limit {
			page.NextCursor = dtos[len(dtos)-1].ID
		}
		httpx.WriteJSON(w, http.StatusOK, page)
	}
}

func handleCreateThread(cmd *assistantcommand.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, ok := httpx.RequireCurrentUserID(w, r)
		if !ok {
			return
		}
		t, err := cmd.CreateThread(r.Context(), userID)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusCreated, newThreadDTO(t))
	}
}

type renameThreadRequest struct {
	Title string `json:"title"`
}

func handleRenameThread(cmd *assistantcommand.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := httpx.ParseIDParam(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		userID, ok := httpx.RequireCurrentUserID(w, r)
		if !ok {
			return
		}
		var req renameThreadRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			httpx.WriteError(w, apperr.Invalid("невалидный JSON"))
			return
		}
		if err := cmd.RenameThread(r.Context(), userID, id, req.Title); err != nil {
			httpx.WriteError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

type pinThreadRequest struct {
	Pinned bool `json:"pinned"`
}

// handlePinThread — PUT итогового состояния закрепления (не переключатель):
// повтор и двойной клик ничего не меняют.
func handlePinThread(cmd *assistantcommand.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := httpx.ParseIDParam(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		userID, ok := httpx.RequireCurrentUserID(w, r)
		if !ok {
			return
		}
		var req pinThreadRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			httpx.WriteError(w, apperr.Invalid("невалидный JSON"))
			return
		}
		if err := cmd.PinThread(r.Context(), userID, id, req.Pinned); err != nil {
			httpx.WriteError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func handleDeleteThread(cmd *assistantcommand.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := httpx.ParseIDParam(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		userID, ok := httpx.RequireCurrentUserID(w, r)
		if !ok {
			return
		}
		if err := cmd.DeleteThread(r.Context(), userID, id); err != nil {
			httpx.WriteError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

type deleteThreadsRequest struct {
	IDs []int64 `json:"ids"`
}

type deleteThreadsResponse struct {
	Deleted []int64 `json:"deleted"`
}

// handleDeleteThreads — массовое удаление: POST, а не DELETE с телом (тело у
// DELETE ломается на прокси). Отвечает id реально удалённых.
func handleDeleteThreads(cmd *assistantcommand.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, ok := httpx.RequireCurrentUserID(w, r)
		if !ok {
			return
		}
		var req deleteThreadsRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			httpx.WriteError(w, apperr.Invalid("невалидный JSON"))
			return
		}
		deleted, err := cmd.DeleteThreads(r.Context(), userID, req.IDs)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, deleteThreadsResponse{Deleted: deleted})
	}
}

type pinThreadsRequest struct {
	IDs    []int64 `json:"ids"`
	Pinned bool    `json:"pinned"`
}

type pinThreadsResponse struct {
	Changed []int64 `json:"changed"`
}

// handlePinThreads — массовое закрепление/открепление (PUT итогового
// состояния). Маршрут без {id}, поэтому не пересекается с .../{id}/pin.
func handlePinThreads(cmd *assistantcommand.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, ok := httpx.RequireCurrentUserID(w, r)
		if !ok {
			return
		}
		var req pinThreadsRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			httpx.WriteError(w, apperr.Invalid("невалидный JSON"))
			return
		}
		changed, err := cmd.PinThreads(r.Context(), userID, req.IDs, req.Pinned)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, pinThreadsResponse{Changed: changed})
	}
}

func handleListMessages(qry *assistantquery.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		threadID, err := httpx.ParseIDParam(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		userID, ok := httpx.RequireCurrentUserID(w, r)
		if !ok {
			return
		}
		params := pagination.ParseParams(r)
		list, total, err := qry.ListMessages(r.Context(), userID, threadID, params.Limit, params.Cursor)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		dtos := make([]messageDTO, len(list))
		for i, m := range list {
			dtos[i] = newMessageDTO(m)
		}
		page := pagination.NewPage(dtos, params, total)
		if len(dtos) == params.Limit {
			page.NextCursor = dtos[len(dtos)-1].ID
		}
		httpx.WriteJSON(w, http.StatusOK, page)
	}
}
