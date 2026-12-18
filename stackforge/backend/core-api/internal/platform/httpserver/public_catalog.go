package httpserver

import (
	"net/http"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"

	coursesdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/courses/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/composition"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/hiddentasks"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/httpx"
)

// Публичная витрина: каталог платформенных курсов для гостя, без входа. Отдаёт
// только то, что уместно показать посетителю сайта, — живые платформенные курсы,
// их программу (названия разделов и уроков, без теории и задач), цену, оценки и
// отзывы с сокращёнными именами авторов. Курсы вузов, черновики и архив сюда не
// попадают вовсе. Ссылка на курс — slug, а не id: адрес читаемый и стабильный.

// publicReviewsLimit — сколько отзывов отдаёт страница курса (остальные — после входа).
const publicReviewsLimit = 10

type publicCourseDTO struct {
	Slug          string   `json:"slug"`
	Title         string   `json:"title"`
	Description   string   `json:"description"`
	Highlights    []string `json:"highlights"`
	Type          string   `json:"type"`
	PriceRub      int      `json:"price_rub"`
	LessonsCount  int      `json:"lessons_count"`
	TasksCount    int      `json:"tasks_count"`
	StudentsCount int      `json:"students_count"`
	// Purchasable — платный курс можно купить на платформе (приём оплаты подключён);
	// иначе доступ к платному курсу выдаёт администратор.
	Purchasable   bool    `json:"purchasable"`
	RatingAverage float64 `json:"rating_average,omitempty"`
	RatingCount   int     `json:"rating_count,omitempty"`
}

// publicLessonDTO — урок в программе: только название и сколько в нём задач.
type publicLessonDTO struct {
	Title      string `json:"title"`
	TasksCount int    `json:"tasks_count"`
}

// publicSectionDTO — раздел программы; Title пуст у уроков без раздела.
type publicSectionDTO struct {
	Title   string            `json:"title"`
	Lessons []publicLessonDTO `json:"lessons"`
}

type publicReviewDTO struct {
	Author    string    `json:"author"`
	Rating    int       `json:"rating"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"created_at"`
}

type publicCourseDetailDTO struct {
	publicCourseDTO
	// CourseID — для перехода в приложение после входа (/courses/{id}).
	CourseID int64              `json:"course_id"`
	Sections []publicSectionDTO `json:"sections"`
	Reviews  []publicReviewDTO  `json:"reviews"`
}

func registerPublicCatalogRoutes(r chi.Router, svc *composition.Services, hidden hiddentasks.Finder, limit func(http.Handler) http.Handler) {
	r.With(limit).Get("/public/courses", handlePublicCourses(svc, hidden))
	r.With(limit).Get("/public/courses/{slug}", handlePublicCourse(svc, hidden))
}

// publicCourses — живые платформенные курсы с объёмом и оценками, как их видит
// гость. Порядок серверный: больше всего студентов, затем новее.
func publicCourses(r *http.Request, svc *composition.Services, hidden hiddentasks.Finder) ([]*coursesdomain.Course, []publicCourseDTO, error) {
	ctx := r.Context()
	all, err := svc.Courses.Query.List(ctx)
	if err != nil {
		return nil, nil, err
	}
	var courses []*coursesdomain.Course
	for _, c := range all {
		if c.Platform() && c.State() == coursesdomain.StateLive {
			courses = append(courses, c)
		}
	}
	ids := make([]int64, len(courses))
	for i, c := range courses {
		ids[i] = c.ID()
	}
	lessons, err := svc.Lessons.Query.CountByCourses(ctx, ids, false)
	if err != nil {
		return nil, nil, err
	}
	tasks, err := svc.Tasks.Query.CountByCourses(ctx, ids)
	if err != nil {
		return nil, nil, err
	}
	hiddenTasks, err := hidden.ByCourses(ctx, ids)
	if err != nil {
		return nil, nil, err
	}
	students, err := svc.Enrollment.Query.CountByCourses(ctx, ids)
	if err != nil {
		return nil, nil, err
	}
	ratings, err := svc.Reviews.Query.Summaries(ctx, ids)
	if err != nil {
		return nil, nil, err
	}
	dtos := make([]publicCourseDTO, len(courses))
	for i, c := range courses {
		dtos[i] = publicCourseDTO{
			Slug: c.Slug().String(), Title: c.Title(), Description: c.Description(), Highlights: c.Highlights(),
			Type: string(c.Type()), PriceRub: c.PriceRub(),
			LessonsCount: lessons[c.ID()], TasksCount: tasks[c.ID()] - len(hiddenTasks[c.ID()]), StudentsCount: students[c.ID()],
			Purchasable: c.PriceRub() > 0 && svc.Orders.Enabled(),
		}
		if s, ok := ratings[c.ID()]; ok {
			dtos[i].RatingAverage, dtos[i].RatingCount = s.Average, s.Count
		}
	}
	order := make([]int, len(courses))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool {
		x, y := dtos[order[a]], dtos[order[b]]
		if x.StudentsCount != y.StudentsCount {
			return x.StudentsCount > y.StudentsCount
		}
		return courses[order[a]].CreatedAt().After(courses[order[b]].CreatedAt())
	})
	sortedCourses := make([]*coursesdomain.Course, len(courses))
	sortedDTOs := make([]publicCourseDTO, len(courses))
	for i, idx := range order {
		sortedCourses[i], sortedDTOs[i] = courses[idx], dtos[idx]
	}
	return sortedCourses, sortedDTOs, nil
}

func handlePublicCourses(svc *composition.Services, hidden hiddentasks.Finder) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, dtos, err := publicCourses(r, svc, hidden)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		w.Header().Set("Cache-Control", "public, max-age=60")
		httpx.WriteJSON(w, http.StatusOK, dtos)
	}
}

func handlePublicCourse(svc *composition.Services, hidden hiddentasks.Finder) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		slug := chi.URLParam(r, "slug")
		courses, dtos, err := publicCourses(r, svc, hidden)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		idx := -1
		for i, c := range courses {
			if c.Slug().String() == slug {
				idx = i
				break
			}
		}
		if idx < 0 {
			httpx.WriteError(w, apperr.NotFound("курс не найден"))
			return
		}
		c := courses[idx]

		modules, err := svc.Lessons.Query.ListModules(ctx, c.ID())
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		moduleTitle := make(map[int64]string, len(modules))
		for _, m := range modules {
			moduleTitle[m.ID()] = m.Title()
		}
		outlines, err := svc.Lessons.Query.OutlinesByCourses(ctx, []int64{c.ID()})
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		tasksByLesson, err := svc.Tasks.Query.IDsGroupedByLesson(ctx, c.ID())
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		// Программа — подряд идущие уроки одного раздела в одну секцию (раздел —
		// подпись на соседних уроках, см. lessons).
		sections := make([]publicSectionDTO, 0)
		var lastModule *int64
		for i, o := range outlines[c.ID()] {
			if i == 0 || !sameModule(lastModule, o.ModuleID) {
				title := ""
				if o.ModuleID != nil {
					title = moduleTitle[*o.ModuleID]
				}
				sections = append(sections, publicSectionDTO{Title: title, Lessons: []publicLessonDTO{}})
			}
			lastModule = o.ModuleID
			s := &sections[len(sections)-1]
			s.Lessons = append(s.Lessons, publicLessonDTO{Title: o.Title, TasksCount: len(tasksByLesson[o.ID])})
		}

		page, err := svc.Reviews.Query.List(ctx, c.ID(), publicReviewsLimit, 0)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		reviews := make([]publicReviewDTO, len(page.Items))
		for i, rv := range page.Items {
			reviews[i] = publicReviewDTO{Author: publicAuthor(rv.AuthorName, rv.Nickname), Rating: rv.Rating, Body: rv.Body, CreatedAt: rv.CreatedAt}
		}

		w.Header().Set("Cache-Control", "public, max-age=60")
		httpx.WriteJSON(w, http.StatusOK, publicCourseDetailDTO{
			publicCourseDTO: dtos[idx], CourseID: c.ID(), Sections: sections, Reviews: reviews,
		})
	}
}

func sameModule(a, b *int64) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

// publicAuthor — имя автора отзыва для гостя: «Алиса И.» (имя и первая буква
// фамилии), без имени — ник. Полное имя студента посторонним не показываем.
func publicAuthor(fullName, nickname string) string {
	parts := strings.Fields(fullName)
	switch {
	case len(parts) >= 2:
		r, _ := utf8.DecodeRuneInString(parts[len(parts)-1])
		return parts[0] + " " + string(r) + "."
	case len(parts) == 1:
		return parts[0]
	default:
		return nickname
	}
}
