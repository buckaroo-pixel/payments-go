package httpserver

import (
	"context"
	"net/http"
	"regexp"
	"slices"
	"strconv"

	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/auth"
	groupsquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/groups/application/query"
	invitesquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/invites/application/query"
	submissionsquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/submissions/application/query"
	tasksquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/tasks/application/query"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/httpx"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/scope"
)

// teacherScope ограничивает преподавателя его студентами: это те, кто состоит в
// потоках, которые он ведёт (admin видит всё). Без этого любой teacher читал и
// оценивал сабмиты, смотрел ростер с почтами и раздавал приглашения по любому
// курсу всей платформы — а вузы друг от друга изолированы. Составной слой
// (groups + submissions + tasks + invites), поэтому живёт здесь, а модули
// сужают выборку по platform/scope, не зная про потоки.
type teacherScope struct {
	groups      *groupsquery.Service
	submissions *submissionsquery.Service
	tasks       *tasksquery.Service
	invites     *invitesquery.Service
}

var (
	taskSubmissionsRe = regexp.MustCompile(`^/tasks/(\d+)/submissions$`)
	gradeRe           = regexp.MustCompile(`^/submissions/(\d+)/grade$`)
	courseRosterRe    = regexp.MustCompile(`^/courses/(\d+)/enrollments$`)
	courseInvitesRe   = regexp.MustCompile(`^/courses/(\d+)/invites$`)
	inviteRe          = regexp.MustCompile(`^/invites/(\d+)$`)
)

func pathID(re *regexp.Regexp, path string) int64 {
	id, _ := strconv.ParseInt(re.FindStringSubmatch(path)[1], 10, 64)
	return id
}

func (t teacherScope) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		claims, ok := auth.ClaimsFromContext(r.Context())
		if !ok || claims.HasRole("admin") || !claims.HasRole("teacher") {
			next.ServeHTTP(w, r)
			return
		}
		teacherID, err := claims.UserID()
		if err != nil {
			next.ServeHTTP(w, r)
			return
		}
		path := r.URL.Path

		ctx, err := t.apply(r.Context(), r.Method, path, teacherID)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// apply возвращает контекст с ограничением для маршрутов, где оно нужно, или
// ошибку, если действие чужое; остальные пути не трогает.
func (t teacherScope) apply(ctx context.Context, method, path string, teacherID int64) (context.Context, error) {
	forbidden := apperr.Forbidden("это не студент вашего потока")
	switch {
	case method == http.MethodGet && taskSubmissionsRe.MatchString(path):
		task, err := t.tasks.Get(ctx, pathID(taskSubmissionsRe, path))
		if err != nil {
			return ctx, err
		}
		ids, _, err := t.groups.TeacherStudentIDs(ctx, teacherID, task.CourseID())
		if err != nil {
			return ctx, err
		}
		return scope.With(ctx, ids), nil

	case method == http.MethodPatch && gradeRe.MatchString(path):
		sub, err := t.submissions.Get(ctx, pathID(gradeRe, path))
		if err != nil {
			return ctx, err
		}
		task, err := t.tasks.Get(ctx, sub.TaskID())
		if err != nil {
			return ctx, err
		}
		ids, _, err := t.groups.TeacherStudentIDs(ctx, teacherID, task.CourseID())
		if err != nil {
			return ctx, err
		}
		if !slices.Contains(ids, sub.UserID()) {
			return ctx, forbidden
		}
		return ctx, nil

	case method == http.MethodGet && courseRosterRe.MatchString(path):
		courseID := pathID(courseRosterRe, path)
		ids, _, err := t.groups.TeacherStudentIDs(ctx, teacherID, &courseID)
		if err != nil {
			return ctx, err
		}
		return scope.With(ctx, ids), nil

	case courseInvitesRe.MatchString(path):
		courseID := pathID(courseInvitesRe, path)
		_, owns, err := t.groups.TeacherStudentIDs(ctx, teacherID, &courseID)
		if err != nil {
			return ctx, err
		}
		if !owns {
			return ctx, apperr.Forbidden("у вас нет потока на этом курсе")
		}
		return ctx, nil

	case method == http.MethodDelete && inviteRe.MatchString(path):
		inv, err := t.invites.Get(ctx, pathID(inviteRe, path))
		if err != nil {
			return ctx, err
		}
		if inv.InvitedBy() != teacherID {
			return ctx, apperr.Forbidden("это приглашение выдал другой преподаватель")
		}
		return ctx, nil
	}
	return ctx, nil
}
