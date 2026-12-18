package httpserver

import (
	"context"
	"net/http"
	"regexp"
	"strconv"

	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/auth"
	coursesquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/courses/application/query"
	coursesdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/courses/domain"
	enrollmentquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/enrollment/application/query"
	lessonsquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/lessons/application/query"
	tasksquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/tasks/application/query"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/hiddentasks"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/httpx"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/scope"
)

// courseAccess решает, кому открыто содержимое курса (теория, условия и
// тесты задач, сдача решений, песочница): записанным на курс, а также
// преподавателям и админам; черновик курса — только админу. Составной с
// courses+enrollment+lessons+tasks, поэтому живёт здесь, а не в модулях (они
// друг о друге не знают).
type courseAccess struct {
	courses    *coursesquery.Service
	enrollment *enrollmentquery.Service
	lessons    *lessonsquery.Service
	tasks      *tasksquery.Service
	hidden     hiddentasks.Finder
}

// isAdmin — админ ли текущий пользователь (только он видит уроки-черновики).
func isAdminCtx(ctx context.Context) bool {
	claims, ok := auth.ClaimsFromContext(ctx)
	return ok && claims.HasRole("admin")
}

// canRead — открыт ли курс текущему пользователю. Несуществующий курс —
// ошибка not found из courses.
func (a courseAccess) canRead(ctx context.Context, courseID int64) (bool, error) {
	claims, ok := auth.ClaimsFromContext(ctx)
	if !ok {
		return false, nil
	}
	c, err := a.courses.Get(ctx, courseID)
	if err != nil {
		return false, err
	}
	if claims.HasRole("admin") {
		return true, nil
	}
	if c.State() == coursesdomain.StateDraft {
		return false, nil
	}
	if claims.HasRole("teacher") {
		return true, nil
	}
	userID, err := claims.UserID()
	if err != nil {
		return false, nil
	}
	return a.enrollment.Enrolled(ctx, userID, courseID)
}

var (
	lessonPathRe      = regexp.MustCompile(`^/lessons/(\d+)$`)
	courseTasksPathRe = regexp.MustCompile(`^/courses/(\d+)/tasks$`)
	courseLessonsRe   = regexp.MustCompile(`^/courses/(\d+)/lessons$`)
	// Содержимое и действия по задаче: условие, тест-кейсы, обсуждение,
	// оценка, сдача, песочница.
	taskPathRe = regexp.MustCompile(`^/tasks/(\d+)(?:/(?:test-cases|comments|reaction|submissions/(?:code|check|manual)|sandbox))?$`)
)

// gate закрывает содержимое курса от не записанных на него: без этого уроки и
// задачи любого курса (включая черновики) читались и решались по подряд
// идущим id. Миссии вне курса не затрагиваются. Непроверенную задачу
// студент не видит вообще (как и в GET /tasks/{id}) — это касается и
// тест-кейсов, сдачи и песочницы. Оглавление курса (GET /courses/{id}/lessons)
// отдаётся всем, но без теории — см. handleListLessonsByCourse.
func (a courseAccess) gate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path

		var courseID int64
		switch {
		case r.Method == http.MethodGet && lessonPathRe.MatchString(path):
			id, _ := strconv.ParseInt(lessonPathRe.FindStringSubmatch(path)[1], 10, 64)
			l, err := a.lessons.Get(r.Context(), id)
			if err != nil {
				httpx.WriteError(w, err)
				return
			}
			// Урок-черновик — только админу: остальным его нет вовсе.
			if !l.Published() && !isAdminCtx(r.Context()) {
				httpx.WriteError(w, apperr.NotFound("урок не найден"))
				return
			}
			courseID = l.CourseID()
		case r.Method == http.MethodGet && courseTasksPathRe.MatchString(path):
			courseID, _ = strconv.ParseInt(courseTasksPathRe.FindStringSubmatch(path)[1], 10, 64)
			// Список задач курса не показывает задачи уроков-черновиков.
			if !isAdminCtx(r.Context()) {
				hidden, err := a.hidden.ForCourse(r.Context(), courseID)
				if err != nil {
					httpx.WriteError(w, err)
					return
				}
				r = r.WithContext(scope.WithHiddenTasks(r.Context(), hidden))
			}
		case r.Method == http.MethodGet && courseLessonsRe.MatchString(path):
			// Оглавление открыто всем (витрина), но черновик — только админу.
			id, _ := strconv.ParseInt(courseLessonsRe.FindStringSubmatch(path)[1], 10, 64)
			c, err := a.courses.Get(r.Context(), id)
			if err != nil {
				httpx.WriteError(w, err)
				return
			}
			if claims, ok := auth.ClaimsFromContext(r.Context()); c.State() == coursesdomain.StateDraft && (!ok || !claims.HasRole("admin")) {
				httpx.WriteError(w, apperr.NotFound("курс не найден"))
				return
			}
			next.ServeHTTP(w, r)
			return
		case taskPathRe.MatchString(path):
			id, _ := strconv.ParseInt(taskPathRe.FindStringSubmatch(path)[1], 10, 64)
			t, err := a.tasks.Get(r.Context(), id)
			if err != nil {
				httpx.WriteError(w, err)
				return
			}
			if claims, ok := auth.ClaimsFromContext(r.Context()); ok && !claims.HasRole("teacher") && !claims.HasRole("admin") && !t.Verified() {
				httpx.WriteError(w, apperr.NotFound("задача не найдена"))
				return
			}
			if t.CourseID() == nil {
				next.ServeHTTP(w, r)
				return
			}
			// Задача урока-черновика — только админу.
			if t.LessonID() != nil && !isAdminCtx(r.Context()) {
				l, err := a.lessons.Get(r.Context(), *t.LessonID())
				if err != nil {
					httpx.WriteError(w, err)
					return
				}
				if !l.Published() {
					httpx.WriteError(w, apperr.NotFound("задача не найдена"))
					return
				}
			}
			courseID = *t.CourseID()
		default:
			next.ServeHTTP(w, r)
			return
		}

		ok, err := a.canRead(r.Context(), courseID)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		if !ok {
			httpx.WriteError(w, apperr.Forbidden("материалы курса доступны только записанным на него"))
			return
		}
		next.ServeHTTP(w, r)
	})
}
