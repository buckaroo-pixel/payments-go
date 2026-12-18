package httpserver

import (
	"net/http"

	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/auth"
	coursesquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/courses/application/query"
	submissionsquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/submissions/application/query"
	tasksquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/tasks/application/query"
	tasksdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/tasks/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/hiddentasks"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/httpx"
)

// similarTaskDTO — похожая задача в блоке «Похожие» страницы задачи: ровно
// то, что нужно строке списка и ссылке (course_id — для адреса курсовой
// задачи), плюс состояние для зрителя (solved/attempted/new).
type similarTaskDTO struct {
	ID         int64    `json:"id"`
	CourseID   *int64   `json:"course_id,omitempty"`
	Title      string   `json:"title"`
	Difficulty string   `json:"difficulty"`
	KyuTier    *int     `json:"kyu_tier,omitempty"`
	DanTier    *int     `json:"dan_tier,omitempty"`
	Tags       []string `json:"tags"`
	State      string   `json:"state"`
}

func newSimilarDTOs(list []*tasksdomain.Task, tags map[int64][]string, states map[int64]string) []similarTaskDTO {
	out := make([]similarTaskDTO, len(list))
	for i, t := range list {
		state := states[t.ID()]
		if state == "" {
			state = "new"
		}
		tt := tags[t.ID()]
		if tt == nil {
			tt = []string{}
		}
		out[i] = similarTaskDTO{
			ID: t.ID(), CourseID: t.CourseID(), Title: t.Title(), Difficulty: string(t.Difficulty()),
			KyuTier: t.KyuTier(), DanTier: t.DanTier(), Tags: tt, State: state,
		}
	}
	return out
}

// handleSimilarTasks — GET /tasks/{id}/similar: составной (tasks — отбор и
// порядок, courses — черновики, скрытые от не-admin, submissions — решено ли
// зрителем), поэтому здесь, а не в модуле tasks. Видимость та же, что у
// поиска: студент — только проверенные задачи, не-admin — без задач
// черновиков курсов. Порядок — серверный (см. tasks Repository.Similar).
func handleSimilarTasks(coursesQry *coursesquery.Service, tasksQry *tasksquery.Service, submissionsQry *submissionsquery.Service, hiddenFinder hiddentasks.Finder) http.HandlerFunc {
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
		claims, hasClaims := auth.ClaimsFromContext(r.Context())
		admin := hasClaims && claims.HasRole("admin")
		staff := admin || (hasClaims && claims.HasRole("teacher"))

		var hidden []int64
		if !admin {
			if hidden, err = draftCourseIDs(r.Context(), coursesQry); err != nil {
				httpx.WriteError(w, err)
				return
			}
		}
		list, err := tasksQry.Similar(r.Context(), taskID, !staff, hidden)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		if !admin {
			if list, err = withoutHiddenLessonTasks(r.Context(), hiddenFinder, list); err != nil {
				httpx.WriteError(w, err)
				return
			}
		}
		ids := make([]int64, len(list))
		for i, t := range list {
			ids[i] = t.ID()
		}
		tags, err := tasksQry.TagsBatch(r.Context(), ids)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		states, err := submissionsQry.ViewerStatesBatch(r.Context(), userID, ids)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, newSimilarDTOs(list, tags, states))
	}
}
