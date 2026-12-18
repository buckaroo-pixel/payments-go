// Package http — HTTP-адаптер модуля courses: DTO (публичный REST-контракт)
// и RegisterRoutes. Файл в пакете http спокойно импортирует net/http —
// собственное имя пакета не создаёт идентификатор внутри себя, конфликт
// возможен только у ВНЕШНИХ импортёров этого пакета — они обязаны брать
// его под алиасом (courseshttp).
package http

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/auth"
	coursescommand "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/courses/application/command"
	coursesquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/courses/application/query"
	coursesdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/courses/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/httpx"
)

// DTO — то, что реально уходит наружу через REST. Отдельно от
// coursesdomain.Course: внутреннее представление агрегата не протекает в
// API-контракт. Модуль-контракт живёт в adapters/in/http, а не в отдельном
// shared-пакете — соседям, которым он нужен, придётся импортировать этот
// пакет под алиасом (courseshttp.DTO).
type DTO struct {
	ID          int64    `json:"id"`
	Slug        string   `json:"slug"`
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Highlights  []string `json:"highlights"`
	Type        string   `json:"type"`
	State       string   `json:"state"`
	// Audience — university | platform (курс для самостоятельного обучения);
	// PriceRub — цена платформенного курса, 0 — бесплатный.
	Audience  string    `json:"audience"`
	PriceRub  int       `json:"price_rub"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func NewDTO(c *coursesdomain.Course) DTO {
	return DTO{
		ID:          c.ID(),
		Slug:        c.Slug().String(),
		Title:       c.Title(),
		Description: c.Description(),
		Highlights:  c.Highlights(),
		Type:        string(c.Type()),
		State:       string(c.State()),
		Audience:    string(c.Audience()),
		PriceRub:    c.PriceRub(),
		CreatedAt:   c.CreatedAt(),
		UpdatedAt:   c.UpdatedAt(),
	}
}

func NewDTOList(list []*coursesdomain.Course) []DTO {
	dtos := make([]DTO, len(list))
	for i, c := range list {
		dtos[i] = NewDTO(c)
	}
	return dtos
}

// RegisterRoutes монтирует HTTP-адаптер модуля на готовый роутер. canManage
// — ролевой гейт (admin), общий для write-операций контента, приходит от
// композиционного корня (см. platform/httpserver), а не собирается здесь.
func RegisterRoutes(r chi.Router, cmd *coursescommand.Service, qry *coursesquery.Service, canManage func(http.Handler) http.Handler) {
	r.Get("/courses", handleList(qry))
	r.Get("/courses/{id}", handleGet(qry))
	r.With(canManage).Post("/courses", handleCreate(cmd))
	r.With(canManage).Patch("/courses/{id}", handleUpdate(cmd))
	r.With(canManage).Delete("/courses/{id}", handleDelete(cmd))
	r.With(canManage).Post("/courses/{id}/publish", handlePublish(cmd))
	r.With(canManage).Post("/courses/{id}/archive", handleArchive(cmd))
	r.With(canManage).Post("/courses/{id}/unarchive", handleUnarchive(cmd))
}

// isAdmin — черновик видят только те, кто его строит (admin), не вузы
// (роль teacher) и не студенты — ни в списке, ни по прямой ссылке (см.
// Волна 2, Блок 2). Тот же приём, что и в groups/adapters/in/http (claims
// из контекста, роль admin).
func isAdmin(r *http.Request) bool {
	claims, ok := auth.ClaimsFromContext(r.Context())
	return ok && claims.HasRole("admin")
}

type courseRequest struct {
	Slug        string `json:"slug"`
	Title       string `json:"title"`
	Description string `json:"description"`
	// Highlights — короткие пункты для карточки витрины (до 6).
	Highlights []string `json:"highlights"`
	Type       string   `json:"type"`
	// Audience — university (по умолчанию) | platform; PriceRub — цена платформенного курса.
	Audience string `json:"audience"`
	PriceRub int    `json:"price_rub"`
}

// updateCourseRequest — без Type: он неизменяем после создания курса (см.
// coursesdomain.Course.Rename), контракт API не должен даже намекать, что
// его можно прислать и что-то изменится.
type updateCourseRequest struct {
	Title       string `json:"title"`
	Description string `json:"description"`
	// Highlights — без поля хайлайты не меняются.
	Highlights *[]string `json:"highlights"`
	// Audience (только у черновика) и PriceRub — без поля не меняются.
	Audience *string `json:"audience"`
	PriceRub *int    `json:"price_rub"`
}

// handleList — весь каталог курсов одним массивом, без пагинации, и это
// сознательно: курсы заводит только admin руками (каталог растёт с
// контентом, а не с использованием платформы — десятки, не тысячи), а
// выбор курса при заведении потока нуждается в полном списке. Растущие
// вместе с использованием списки (ростер, приглашения, заявки, очередь
// проверки) пагинированы — см. internal/pagination.
func handleList(qry *coursesquery.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		list, err := qry.List(r.Context())
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		if !isAdmin(r) {
			visible := make([]*coursesdomain.Course, 0, len(list))
			for _, c := range list {
				if c.State() != coursesdomain.StateDraft {
					visible = append(visible, c)
				}
			}
			list = visible
		}
		httpx.WriteJSON(w, http.StatusOK, NewDTOList(list))
	}
}

func handleGet(qry *coursesquery.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := httpx.ParseIDParam(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		c, err := qry.Get(r.Context(), id)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		// Черновик не отдаётся по прямой ссылке никому, кроме admin — тот же
		// принцип, что и в handleList, только на одну запись (см. isAdmin).
		if c.State() == coursesdomain.StateDraft && !isAdmin(r) {
			httpx.WriteError(w, apperr.NotFound("курс не найден"))
			return
		}
		httpx.WriteJSON(w, http.StatusOK, NewDTO(c))
	}
}

func handlePublish(cmd *coursescommand.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := httpx.ParseIDParam(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		c, err := cmd.Publish(r.Context(), id)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, NewDTO(c))
	}
}

func handleArchive(cmd *coursescommand.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := httpx.ParseIDParam(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		c, err := cmd.Archive(r.Context(), id)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, NewDTO(c))
	}
}

func handleUnarchive(cmd *coursescommand.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := httpx.ParseIDParam(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		c, err := cmd.Unarchive(r.Context(), id)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, NewDTO(c))
	}
}

func handleCreate(cmd *coursescommand.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req courseRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			httpx.WriteError(w, apperr.Invalid("невалидный JSON"))
			return
		}
		c, err := cmd.Create(r.Context(), req.Slug, req.Title, req.Description, req.Highlights, req.Type, coursesdomain.Offer{Audience: coursesdomain.Audience(req.Audience), PriceRub: req.PriceRub})
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusCreated, NewDTO(c))
	}
}

func handleUpdate(cmd *coursescommand.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := httpx.ParseIDParam(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		var req updateCourseRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			httpx.WriteError(w, apperr.Invalid("невалидный JSON"))
			return
		}
		c, err := cmd.Update(r.Context(), id, req.Title, req.Description, req.Highlights, req.Audience, req.PriceRub)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, NewDTO(c))
	}
}

func handleDelete(cmd *coursescommand.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := httpx.ParseIDParam(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		if err := cmd.Delete(r.Context(), id); err != nil {
			httpx.WriteError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}
