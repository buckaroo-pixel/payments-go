package httpserver

import (
	"context"
	"net/http"
	"sort"

	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/auth"
	coursesquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/courses/application/query"
	coursesdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/courses/domain"
	enrollmentquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/enrollment/application/query"
	lessonsquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/lessons/application/query"
	reviewsquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/reviews/application/query"
	submissionsquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/submissions/application/query"
	tasksquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/tasks/application/query"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/hiddentasks"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/httpx"
)

// courseCatalogItemDTO — карточка витрины «Курсы»: курс, объём содержимого
// и место зрителя в нём. Progress — только у записанного. CanOpen —
// записан, или преподаватель/админ (они открывают любой курс).
type courseCatalogItemDTO struct {
	ID          int64    `json:"id"`
	Slug        string   `json:"slug"`
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Highlights  []string `json:"highlights"`
	Type        string   `json:"type"`
	State       string   `json:"state"`
	// Audience — university | platform; PriceRub — цена платформенного курса (0 — бесплатный).
	Audience string `json:"audience"`
	PriceRub int    `json:"price_rub"`
	// EnrollMode — что зритель может сделать с курсом: enrolled | open | buy | paid | invite | closed.
	EnrollMode string `json:"enroll_mode"`
	// RatingAverage/RatingCount — оценки студентов (только у платформенных курсов с отзывами).
	RatingAverage float64 `json:"rating_average,omitempty"`
	RatingCount   int     `json:"rating_count,omitempty"`
	LessonsCount  int     `json:"lessons_count"`
	TasksCount    int     `json:"tasks_count"`
	Enrolled      bool    `json:"enrolled"`
	Progress      *int    `json:"progress,omitempty"`
	CanOpen       bool    `json:"can_open"`
	// StudentsCount — сколько записано на курс.
	StudentsCount int `json:"students_count"`
	// NextLesson — урок, с которого зрителю продолжать (первый по порядку
	// с задачами, где решено не всё); только у записанного и не прошедшего курс.
	NextLesson *nextLessonDTO `json:"next_lesson,omitempty"`
}

// nextLessonDTO — короткая ссылка на урок для кнопки «Продолжить».
type nextLessonDTO struct {
	ID    int64  `json:"id"`
	Title string `json:"title"`
}

// catalogOrder — место карточки на витрине: сначала курсы, которые зритель
// проходит, затем пройденные им, затем остальные; архив — в самом конце.
func catalogOrder(item courseCatalogItemDTO) int {
	switch {
	case item.Enrolled && *item.Progress < 100:
		return 0
	case item.Enrolled:
		return 1
	case item.State == string(coursesdomain.StateArchived):
		return 3
	default:
		return 2
	}
}

// handleCourseCatalog — витрина «Курсы» (GET /courses/catalog), составной
// с enrollment (запись и прогресс зрителя) и lessons/tasks (объём курса);
// ни один из них не должен знать про остальные. Видимость — как у
// GET /courses: черновики видит только admin. Порядок — серверный
// (catalogOrder, при равенстве — порядок courses.List).
func handleCourseCatalog(coursesQry *coursesquery.Service, enrollmentQry *enrollmentquery.Service, lessonsQry *lessonsquery.Service, tasksQry *tasksquery.Service, submissionsQry *submissionsquery.Service, hidden hiddentasks.Finder, reviewsQry *reviewsquery.Service, paymentsEnabled bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		userID, ok := httpx.RequireCurrentUserID(w, r)
		if !ok {
			return
		}
		claims, hasClaims := auth.ClaimsFromContext(ctx)
		admin := hasClaims && claims.HasRole("admin")
		staff := admin || (hasClaims && claims.HasRole("teacher"))

		all, err := coursesQry.List(ctx)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		courses := make([]*coursesdomain.Course, 0, len(all))
		for _, c := range all {
			if admin || c.State() != coursesdomain.StateDraft {
				courses = append(courses, c)
			}
		}

		courseIDs := make([]int64, len(courses))
		for i, c := range courses {
			courseIDs[i] = c.ID()
		}
		progress, err := enrollmentQry.ProgressFor(ctx, courseIDs, []int64{userID})
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		// Витрина считает то, что видит студент: опубликованные уроки и их
		// задачи (черновики — только в мастерской, см. admin/courses-overview).
		lessonCounts, err := lessonsQry.CountByCourses(ctx, courseIDs, false)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		taskCounts, err := tasksQry.CountByCourses(ctx, courseIDs)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		hiddenTasks, err := hidden.ByCourses(ctx, courseIDs)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		for id, set := range hiddenTasks {
			taskCounts[id] -= len(set)
		}

		studentCounts, err := enrollmentQry.CountByCourses(ctx, courseIDs)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}

		ratings, err := reviewsQry.Summaries(ctx, courseIDs)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}

		items := make([]courseCatalogItemDTO, len(courses))
		for i, c := range courses {
			item := courseCatalogItemDTO{
				ID: c.ID(), Slug: c.Slug().String(), Title: c.Title(), Description: c.Description(), Highlights: c.Highlights(),
				Type: string(c.Type()), State: string(c.State()),
				Audience: string(c.Audience()), PriceRub: c.PriceRub(),
				LessonsCount: lessonCounts[c.ID()], TasksCount: taskCounts[c.ID()],
				StudentsCount: studentCounts[c.ID()],
			}
			if p, ok := progress[c.ID()][userID]; ok {
				item.Enrolled = true
				item.Progress = &p
			}
			item.EnrollMode = enrollMode(c, item.Enrolled, paymentsEnabled)
			if sum, ok := ratings[c.ID()]; ok && c.Platform() {
				item.RatingAverage, item.RatingCount = sum.Average, sum.Count
			}
			item.CanOpen = staff || item.Enrolled
			items[i] = item
		}
		if err := fillNextLessons(ctx, items, lessonsQry, tasksQry, submissionsQry, userID); err != nil {
			httpx.WriteError(w, err)
			return
		}
		sort.SliceStable(items, func(a, b int) bool { return catalogOrder(items[a]) < catalogOrder(items[b]) })

		httpx.WriteJSON(w, http.StatusOK, items)
	}
}

// fillNextLessons — NextLesson для курсов, которые зритель проходит: первый по
// порядку урок с задачами, где решено не всё (то же правило, что
// findNextLesson во фронте на странице курса). Число запросов не зависит от
// числа курсов: оглавление без теории, задачи по урокам и пройденные задачи
// зрителя читаются по одному запросу на весь набор курсов, а не по два на
// каждый курс; история зрителя целиком не выгружается.
func fillNextLessons(ctx context.Context, items []courseCatalogItemDTO, lessonsQry *lessonsquery.Service, tasksQry *tasksquery.Service, submissionsQry *submissionsquery.Service, userID int64) error {
	var courseIDs []int64
	for _, it := range items {
		if it.Enrolled && it.Progress != nil && *it.Progress < 100 {
			courseIDs = append(courseIDs, it.ID)
		}
	}
	if len(courseIDs) == 0 {
		return nil
	}
	outlines, err := lessonsQry.OutlinesByCourses(ctx, courseIDs)
	if err != nil {
		return err
	}
	tasksByCourse, err := tasksQry.LessonTaskIDsByCourses(ctx, courseIDs)
	if err != nil {
		return err
	}
	var allTaskIDs []int64
	for _, byLesson := range tasksByCourse {
		for _, ids := range byLesson {
			allTaskIDs = append(allTaskIDs, ids...)
		}
	}
	solvedIDs, err := submissionsQry.SolvedAmong(ctx, userID, allTaskIDs)
	if err != nil {
		return err
	}
	solved := make(map[int64]bool, len(solvedIDs))
	for _, id := range solvedIDs {
		solved[id] = true
	}
	for i := range items {
		it := &items[i]
		if !it.Enrolled || it.Progress == nil || *it.Progress >= 100 {
			continue
		}
		for _, l := range outlines[it.ID] {
			taskIDs := tasksByCourse[it.ID][l.ID]
			passed := 0
			for _, id := range taskIDs {
				if solved[id] {
					passed++
				}
			}
			if len(taskIDs) > 0 && passed < len(taskIDs) {
				it.NextLesson = &nextLessonDTO{ID: l.ID, Title: l.Title}
				break
			}
		}
	}
	return nil
}
