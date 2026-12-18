package httpserver

import (
	"context"
	"net/http"
	"strings"
	"unicode/utf8"

	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/auth"
	coursesquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/courses/application/query"
	coursesdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/courses/domain"
	tasksquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/tasks/application/query"
	tasksdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/tasks/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/hiddentasks"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/httpx"
)

const (
	searchMinLen   = 2
	searchMaxLen   = 100
	searchPerGroup = 8
)

type searchCourseDTO struct {
	ID    int64  `json:"id"`
	Title string `json:"title"`
	Type  string `json:"type"`
	State string `json:"state"`
}

type searchTaskDTO struct {
	ID       int64  `json:"id"`
	Title    string `json:"title"`
	Type     string `json:"type"`
	CourseID *int64 `json:"course_id,omitempty"`
}

type searchResponse struct {
	Courses []searchCourseDTO `json:"courses"`
	Tasks   []searchTaskDTO   `json:"tasks"`
}

func newSearchResponse(courses []*coursesdomain.Course, tasks []*tasksdomain.Task) searchResponse {
	res := searchResponse{Courses: make([]searchCourseDTO, len(courses)), Tasks: make([]searchTaskDTO, len(tasks))}
	for i, c := range courses {
		res.Courses[i] = searchCourseDTO{ID: c.ID(), Title: c.Title(), Type: string(c.Type()), State: string(c.State())}
	}
	for i, t := range tasks {
		res.Tasks[i] = searchTaskDTO{ID: t.ID(), Title: t.Title(), Type: string(t.Type()), CourseID: t.CourseID()}
	}
	return res
}

// normalizeSearchQuery — обрезка пробелов и потолок длины (защита от
// огромных шаблонов ILIKE); ok=false, если запрос короче минимума.
func normalizeSearchQuery(q string) (string, bool) {
	q = strings.TrimSpace(q)
	if utf8.RuneCountInString(q) < searchMinLen {
		return "", false
	}
	if r := []rune(q); len(r) > searchMaxLen {
		q = string(r[:searchMaxLen])
	}
	return q, true
}

// handleSearch — поиск по курсам и задачам (Волна 2, Блок 9). Поиск идёт в
// SQL по триграммным индексам, а видимость вшита в сам запрос, а не
// фильтруется после: не-admin не видит черновики курсов и задачи таких
// курсов, студент — ещё и непроверенные задачи (те же правила, что у
// списков /courses и /tasks — поиск не обход видимости).
func handleSearch(coursesQry *coursesquery.Service, tasksQry *tasksquery.Service, hiddenFinder hiddentasks.Finder) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q, ok := normalizeSearchQuery(r.URL.Query().Get("q"))
		if !ok {
			httpx.WriteJSON(w, http.StatusOK, newSearchResponse(nil, nil))
			return
		}
		claims, hasClaims := auth.ClaimsFromContext(r.Context())
		admin := hasClaims && claims.HasRole("admin")
		staff := admin || (hasClaims && claims.HasRole("teacher"))

		courses, err := coursesQry.Search(r.Context(), q, admin, searchPerGroup)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		var hidden []int64
		if !admin {
			if hidden, err = draftCourseIDs(r.Context(), coursesQry); err != nil {
				httpx.WriteError(w, err)
				return
			}
		}
		tasks, err := tasksQry.Search(r.Context(), q, !staff, hidden, searchPerGroup)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		if !admin {
			if tasks, err = withoutHiddenLessonTasks(r.Context(), hiddenFinder, tasks); err != nil {
				httpx.WriteError(w, err)
				return
			}
		}
		httpx.WriteJSON(w, http.StatusOK, newSearchResponse(courses, tasks))
	}
}

func draftCourseIDs(ctx context.Context, q *coursesquery.Service) ([]int64, error) {
	return q.ListDraftIDs(ctx)
}

// withoutHiddenLessonTasks выкидывает задачи уроков-черновиков (см.
// platform/hiddentasks). Черновиков уроков немного, поэтому фильтр — после
// выборки, а не в SQL; в редком случае выдача чуть короче лимита.
func withoutHiddenLessonTasks(ctx context.Context, f hiddentasks.Finder, tasks []*tasksdomain.Task) ([]*tasksdomain.Task, error) {
	hidden, err := f.All(ctx)
	if err != nil || len(hidden) == 0 {
		return tasks, err
	}
	skip := make(map[int64]bool, len(hidden))
	for _, id := range hidden {
		skip[id] = true
	}
	kept := tasks[:0:0]
	for _, t := range tasks {
		if !skip[t.ID()] {
			kept = append(kept, t)
		}
	}
	return kept, nil
}
