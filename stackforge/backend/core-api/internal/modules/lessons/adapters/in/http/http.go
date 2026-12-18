// Package http — HTTP-адаптер модуля lessons — без GET /lessons/{id} и без
// GET /courses/{id}/lessons: тот отдаёт урок вместе со своей практикой
// (tasks) и статусами по задачам (submissions) — композиция трёх модулей,
// живёт в platform/httpserver, а не здесь (lessons не может зависеть ни от
// tasks, ни от submissions — у tasks и так уже есть обратная зависимость на
// lessons, см. package doc в lessons/domain).
package http

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	lessonscommand "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/lessons/application/command"
	lessonsquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/lessons/application/query"
	lessonsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/lessons/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/httpx"
)

// DTO — полное представление урока. Теория видна всем (в отличие от
// checker_script/diagnostic_script у задач) — она и есть учебный материал.
type DTO struct {
	ID       int64  `json:"id"`
	CourseID int64  `json:"course_id"`
	Slug     string `json:"slug"`
	Title    string `json:"title"`
	Theory   string `json:"theory"`
	Position int    `json:"position"`
	// State — draft | published; черновик видит только admin.
	State string `json:"state"`
	// ModuleID — раздел курса; null — урок без раздела.
	ModuleID  *int64    `json:"module_id"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func NewDTO(l *lessonsdomain.Lesson) DTO {
	return DTO{
		ID: l.ID(), CourseID: l.CourseID(), Slug: l.Slug().String(), Title: l.Title(),
		Theory: l.Theory(), Position: l.Position(), State: string(l.State()), ModuleID: l.ModuleID(),
		CreatedAt: l.CreatedAt(), UpdatedAt: l.UpdatedAt(),
	}
}

func RegisterRoutes(r chi.Router, cmd *lessonscommand.Service, qry *lessonsquery.Service, canManage func(http.Handler) http.Handler) {
	r.With(canManage).Post("/courses/{id}/lessons", handleCreate(cmd))
	r.With(canManage).Put("/courses/{id}/lessons/order", handleReorder(cmd))
	r.With(canManage).Put("/courses/{id}/structure", handleStructure(cmd))
	r.With(canManage).Post("/courses/{id}/modules", handleCreateModule(cmd))
	r.With(canManage).Patch("/modules/{id}", handleRenameModule(cmd))
	r.With(canManage).Delete("/modules/{id}", handleDeleteModule(cmd))
	r.With(canManage).Patch("/lessons/{id}", handleUpdate(cmd))
	r.With(canManage).Post("/lessons/{id}/publish", handleSetState(cmd.Publish))
	r.With(canManage).Post("/lessons/{id}/unpublish", handleSetState(cmd.Unpublish))
	r.With(canManage).Delete("/lessons/{id}", handleDelete(cmd))
}

type lessonRequest struct {
	Slug     string `json:"slug"`
	Title    string `json:"title"`
	Theory   string `json:"theory"`
	Position int    `json:"position"`
	// ModuleID — раздел нового урока (необязателен).
	ModuleID *int64 `json:"module_id"`
	// State — только при создании (draft | published, пусто — published);
	// у существующего урока состояние меняют publish/unpublish.
	State string `json:"state"`
}

func (r lessonRequest) draft() lessonsdomain.Draft {
	return lessonsdomain.Draft{Slug: r.Slug, Title: r.Title, Theory: r.Theory, Position: r.Position, State: lessonsdomain.State(r.State), ModuleID: r.ModuleID}
}

func handleCreate(cmd *lessonscommand.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		courseID, err := httpx.ParseIDParam(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		var req lessonRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			httpx.WriteError(w, apperr.Invalid("невалидный JSON"))
			return
		}
		l, err := cmd.Create(r.Context(), courseID, req.draft())
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusCreated, NewDTO(l))
	}
}

func handleUpdate(cmd *lessonscommand.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := httpx.ParseIDParam(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		var req lessonRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			httpx.WriteError(w, apperr.Invalid("невалидный JSON"))
			return
		}
		l, err := cmd.Update(r.Context(), id, req.draft())
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, NewDTO(l))
	}
}

func handleDelete(cmd *lessonscommand.Service) http.HandlerFunc {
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

// reorderRequest — все уроки курса в новом порядке.
type reorderRequest struct {
	LessonIDs []int64 `json:"lesson_ids"`
}

func handleReorder(cmd *lessonscommand.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		courseID, err := httpx.ParseIDParam(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		var req reorderRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			httpx.WriteError(w, apperr.Invalid("невалидный JSON"))
			return
		}
		if err := cmd.Reorder(r.Context(), courseID, req.LessonIDs); err != nil {
			httpx.WriteError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// handleSetState — POST /lessons/{id}/publish и /unpublish: возвращает урок.
func handleSetState(change func(ctx context.Context, id int64) (*lessonsdomain.Lesson, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := httpx.ParseIDParam(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		l, err := change(r.Context(), id)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, NewDTO(l))
	}
}

// ModuleDTO — раздел курса.
type ModuleDTO struct {
	ID       int64  `json:"id"`
	CourseID int64  `json:"course_id"`
	Title    string `json:"title"`
	Position int    `json:"position"`
}

func NewModuleDTO(m *lessonsdomain.Module) ModuleDTO {
	return ModuleDTO{ID: m.ID(), CourseID: m.CourseID(), Title: m.Title(), Position: m.Position()}
}

type moduleRequest struct {
	Title string `json:"title"`
}

func handleCreateModule(cmd *lessonscommand.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		courseID, err := httpx.ParseIDParam(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		var req moduleRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			httpx.WriteError(w, apperr.Invalid("невалидный JSON"))
			return
		}
		m, err := cmd.CreateModule(r.Context(), courseID, req.Title)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusCreated, NewModuleDTO(m))
	}
}

func handleRenameModule(cmd *lessonscommand.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := httpx.ParseIDParam(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		var req moduleRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			httpx.WriteError(w, apperr.Invalid("невалидный JSON"))
			return
		}
		m, err := cmd.RenameModule(r.Context(), id, req.Title)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, NewModuleDTO(m))
	}
}

func handleDeleteModule(cmd *lessonscommand.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := httpx.ParseIDParam(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		if err := cmd.DeleteModule(r.Context(), id); err != nil {
			httpx.WriteError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// structureRequest — структура курса целиком: уроки в порядке прохождения (у
// каждого раздел или null) и разделы в порядке автора.
type structureRequest struct {
	Lessons []struct {
		ID       int64  `json:"id"`
		ModuleID *int64 `json:"module_id"`
	} `json:"lessons"`
	Modules []int64 `json:"modules"`
}

func handleStructure(cmd *lessonscommand.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		courseID, err := httpx.ParseIDParam(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		var req structureRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			httpx.WriteError(w, apperr.Invalid("невалидный JSON"))
			return
		}
		placements := make([]lessonsdomain.Placement, len(req.Lessons))
		for i, l := range req.Lessons {
			placements[i] = lessonsdomain.Placement{LessonID: l.ID, ModuleID: l.ModuleID}
		}
		if err := cmd.ApplyStructure(r.Context(), courseID, placements, req.Modules); err != nil {
			httpx.WriteError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}
