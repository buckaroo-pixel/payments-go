// Package http — HTTP-адаптер модуля — колокольчик в шапке, только свои
// уведомления, без ролевого гейта.
package http

import (
	"encoding/json"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/lifecycle"
	"io"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	notificationscommand "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/notifications/application/command"
	notificationsquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/notifications/application/query"
	notificationsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/notifications/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/pagination"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/httpx"
)

// DTO — то, что уходит наружу через REST для одного уведомления.
type DTO struct {
	ID        int64      `json:"id"`
	Kind      string     `json:"kind"`
	Title     string     `json:"title"`
	Body      string     `json:"body"`
	Link      *string    `json:"link,omitempty"`
	ReadAt    *time.Time `json:"read_at,omitempty"`
	CreatedAt time.Time  `json:"created_at"`
}

func NewDTO(n *notificationsdomain.Notification) DTO {
	return DTO{
		ID:        n.ID(),
		Kind:      n.Kind(),
		Title:     n.Title(),
		Body:      n.Body(),
		Link:      n.Link(),
		ReadAt:    n.ReadAt(),
		CreatedAt: n.CreatedAt(),
	}
}

func NewDTOList(list []*notificationsdomain.Notification) []DTO {
	dtos := make([]DTO, len(list))
	for i, n := range list {
		dtos[i] = NewDTO(n)
	}
	return dtos
}

// emailConfigured — подключена ли на сервере отправка почты (экран настроек говорит
// об этом честно: без неё письма не уходят).
func RegisterRoutes(r chi.Router, cmd *notificationscommand.Service, qry *notificationsquery.Service, emailConfigured bool) {
	r.Get("/me/notifications", handleList(qry))
	r.Get("/me/notifications/unread-count", handleUnreadCount(qry))
	r.Get("/me/notifications/stream", handleStream(qry))
	r.Patch("/me/notifications/{id}/read", handleMarkRead(cmd))
	r.Post("/me/notifications/read-all", handleMarkAllRead(cmd))
	// Настройки уведомлений: каналы (колокольчик, почта) по категориям.
	r.Get("/me/notification-settings", handleGetSettings(qry, emailConfigured))
	r.Put("/me/notification-settings", handleSaveSettings(cmd, qry, emailConfigured))
}

func handleList(qry *notificationsquery.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, ok := httpx.RequireCurrentUserID(w, r)
		if !ok {
			return
		}

		params := pagination.ParseParams(r)
		list, total, err := qry.ListByUser(r.Context(), userID, params.Limit, params.Cursor)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		dtos := NewDTOList(list)
		page := pagination.NewPage(dtos, params, total)
		if len(dtos) == params.Limit {
			page.NextCursor = dtos[len(dtos)-1].ID
		}
		httpx.WriteJSON(w, http.StatusOK, page)
	}
}

type unreadCountResponse struct {
	Count int `json:"count"`
}

func handleUnreadCount(qry *notificationsquery.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, ok := httpx.RequireCurrentUserID(w, r)
		if !ok {
			return
		}

		count, err := qry.CountUnread(r.Context(), userID)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, unreadCountResponse{Count: count})
	}
}

func handleMarkRead(cmd *notificationscommand.Service) http.HandlerFunc {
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

		if err := cmd.MarkRead(r.Context(), userID, id); err != nil {
			httpx.WriteError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func handleMarkAllRead(cmd *notificationscommand.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, ok := httpx.RequireCurrentUserID(w, r)
		if !ok {
			return
		}

		if err := cmd.MarkAllRead(r.Context(), userID); err != nil {
			httpx.WriteError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

const (
	// streamPing — комментарий-пинг, чтобы прокси не закрыли молчащее
	// соединение по таймауту простоя.
	streamPing = 25 * time.Second
	// streamLifetime — поток закрывается сам раньше, чем истекает
	// access-токен (15 минут): браузер переподключается, и web заново
	// достаёт свежий токен из сессии.
	streamLifetime = 10 * time.Minute
	// streamWriteDeadline — дедлайн на каждую запись; общий WriteTimeout
	// сервера (120 с) долгоживущий поток иначе оборвал бы.
	streamWriteDeadline = 30 * time.Second
)

// handleStream — Server-Sent Events: событие changed приходит, как только у
// пользователя создано или прочитано уведомление. Данных в событии нет —
// клиент по нему перечитывает список обычным GET.
func handleStream(qry *notificationsquery.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, ok := httpx.RequireCurrentUserID(w, r)
		if !ok {
			return
		}
		changes, stop := qry.Watch(userID)
		defer stop()

		h := w.Header()
		h.Set("Content-Type", "text/event-stream")
		h.Set("Cache-Control", "no-cache")
		h.Set("X-Accel-Buffering", "no")
		w.WriteHeader(http.StatusOK)

		rc := http.NewResponseController(w)
		write := func(msg string) bool {
			_ = rc.SetWriteDeadline(time.Now().Add(streamWriteDeadline))
			if _, err := io.WriteString(w, msg); err != nil {
				return false
			}
			return rc.Flush() == nil
		}
		if !write("retry: 3000\n\n") {
			return
		}

		ping := time.NewTicker(streamPing)
		defer ping.Stop()
		lifetime := time.NewTimer(streamLifetime)
		defer lifetime.Stop()
		for {
			select {
			case <-r.Context().Done():
				return
			case <-lifecycle.Done():
				// Процесс останавливается: закрываем поток, браузер переподключится
				// (retry) уже к новому экземпляру.
				return
			case <-lifetime.C:
				return
			case <-ping.C:
				if !write(": ping\n\n") {
					return
				}
			case <-changes:
				if !write("event: changed\ndata: {}\n\n") {
					return
				}
			}
		}
	}
}

// settingDTO — категория уведомлений и каналы пользователя.
type settingDTO struct {
	Category    string `json:"category"`
	Title       string `json:"title"`
	Description string `json:"description"`
	InApp       bool   `json:"in_app"`
	Email       bool   `json:"email"`
}

// settingsDTO — настройки уведомлений. EmailConfigured — подключена ли на сервере
// отправка почты: пока нет, письма не уходят (экран говорит об этом честно).
type settingsDTO struct {
	EmailConfigured bool `json:"email_configured"`
	// EmailMode — «instant» (письма сразу) или «daily» (один дайджест в день); Timezone —
	// пояс, по которому считается утро дайджеста.
	EmailMode  string       `json:"email_mode"`
	Timezone   string       `json:"timezone"`
	Categories []settingDTO `json:"categories"`
}

func handleGetSettings(qry *notificationsquery.Service, emailConfigured bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, ok := httpx.RequireCurrentUserID(w, r)
		if !ok {
			return
		}
		items, err := qry.Settings(r.Context(), userID)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		email, err := qry.EmailSettings(r.Context(), userID)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		dto := settingsDTO{EmailConfigured: emailConfigured, EmailMode: string(email.Mode), Timezone: email.Timezone, Categories: make([]settingDTO, len(items))}
		for i, it := range items {
			dto.Categories[i] = settingDTO{Category: string(it.Category), Title: it.Title, Description: it.Description, InApp: it.Channels.InApp, Email: it.Channels.Email}
		}
		httpx.WriteJSON(w, http.StatusOK, dto)
	}
}

type saveSettingsRequest struct {
	// EmailMode и Timezone необязательны: не присланное не меняется.
	EmailMode *string `json:"email_mode"`
	Timezone  *string `json:"timezone"`
	Settings  []struct {
		Category string `json:"category"`
		InApp    bool   `json:"in_app"`
		Email    bool   `json:"email"`
	} `json:"settings"`
}

// handleSaveSettings — PUT /me/notification-settings: итоговое состояние присланных
// категорий (повтор ничего не меняет); остальные категории не затрагиваются.
func handleSaveSettings(cmd *notificationscommand.Service, qry *notificationsquery.Service, emailConfigured bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, ok := httpx.RequireCurrentUserID(w, r)
		if !ok {
			return
		}
		var req saveSettingsRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			httpx.WriteError(w, apperr.Invalid("невалидный JSON"))
			return
		}
		prefs := make(map[notificationsdomain.Category]notificationsdomain.Channels, len(req.Settings))
		for _, s := range req.Settings {
			c, err := notificationsdomain.ParseCategory(s.Category)
			if err != nil {
				httpx.WriteError(w, err)
				return
			}
			prefs[c] = notificationsdomain.Channels{InApp: s.InApp, Email: s.Email}
		}
		if err := cmd.SaveEmailSettings(r.Context(), userID, req.EmailMode, req.Timezone); err != nil {
			httpx.WriteError(w, err)
			return
		}
		if err := cmd.SaveSettings(r.Context(), userID, prefs); err != nil {
			httpx.WriteError(w, err)
			return
		}
		handleGetSettings(qry, emailConfigured)(w, r)
	}
}
