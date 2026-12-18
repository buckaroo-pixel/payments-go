package http

import (
	"encoding/json"
	"net/http"
	"time"

	groupscommand "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/groups/application/command"
	groupsquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/groups/application/query"
	groupsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/groups/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/httpx"
)

// scheduleLessonDTO — урок в расписании потока; у урока без дат opens_at и due_at пусты.
type scheduleLessonDTO struct {
	LessonID int64      `json:"lesson_id"`
	Title    string     `json:"title"`
	OpensAt  *time.Time `json:"opens_at"`
	DueAt    *time.Time `json:"due_at"`
}

// scheduleDTO — расписание потока: все опубликованные уроки курса в порядке курса.
type scheduleDTO struct {
	Group   journalGroupDTO     `json:"group"`
	Lessons []scheduleLessonDTO `json:"lessons"`
}

func handleSchedule(qry *groupsquery.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := httpx.ParseIDParam(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		actorID, isAdmin, err := actor(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		v, err := qry.Schedule(r.Context(), actorID, isAdmin, id)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		g := v.Group
		dto := scheduleDTO{
			Group:   journalGroupDTO{ID: g.ID(), Name: g.Name(), Institution: g.Institution(), Term: g.Term(), CourseID: g.CourseID()},
			Lessons: make([]scheduleLessonDTO, len(v.Lessons)),
		}
		for i, l := range v.Lessons {
			dto.Lessons[i] = scheduleLessonDTO{LessonID: l.LessonID, Title: l.Title, OpensAt: l.OpensAt, DueAt: l.DueAt}
		}
		httpx.WriteJSON(w, http.StatusOK, dto)
	}
}

type scheduleRequest struct {
	Items []struct {
		LessonID int64      `json:"lesson_id"`
		OpensAt  *time.Time `json:"opens_at"`
		DueAt    *time.Time `json:"due_at"`
	} `json:"items"`
}

// handleSetSchedule — PUT /groups/{id}/schedule: расписание целиком. Урок, которого
// нет в items или у которого обе даты пусты, остаётся без расписания.
func handleSetSchedule(cmd *groupscommand.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := httpx.ParseIDParam(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		actorID, isAdmin, err := actor(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		var req scheduleRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			httpx.WriteError(w, apperr.Invalid("невалидный JSON"))
			return
		}
		entries := make([]groupsdomain.ScheduleEntry, len(req.Items))
		for i, it := range req.Items {
			entries[i] = groupsdomain.ScheduleEntry{LessonID: it.LessonID, OpensAt: it.OpensAt, DueAt: it.DueAt}
		}
		if err := cmd.SetSchedule(r.Context(), actorID, isAdmin, id, entries); err != nil {
			httpx.WriteError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}
