package bridge

import (
	"context"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/hiddentasks"
	"slices"

	assistantport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/assistant/application/port"
	coursesquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/courses/application/query"
	coursesdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/courses/domain"
	duelsquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/duels/application/query"
	enrollmentquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/enrollment/application/query"
	lessonsquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/lessons/application/query"
	rankquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/rank/application/query"
	submissionsquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/submissions/application/query"
	tasksquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/tasks/application/query"
	usersquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/users/application/query"
	usersdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/users/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
)

// AssistantCourses — мост инструментов Stacky к курсам и прогрессу
// пользователя. Видимость как в витрине «Курсы»: черновики видит только
// администратор; прогресс — всегда только самого пользователя.
type AssistantCourses struct {
	courses     *coursesquery.Service
	enrollment  *enrollmentquery.Service
	lessons     *lessonsquery.Service
	tasks       *tasksquery.Service
	submissions *submissionsquery.Service
	rank        *rankquery.Service
	duels       *duelsquery.Service
	users       *usersquery.Service
	hidden      hiddentasks.Finder
}

func NewAssistantCourses(courses *coursesquery.Service, enrollment *enrollmentquery.Service, lessons *lessonsquery.Service, tasks *tasksquery.Service,
	submissions *submissionsquery.Service, rank *rankquery.Service, duels *duelsquery.Service, users *usersquery.Service, hidden hiddentasks.Finder) *AssistantCourses {
	return &AssistantCourses{courses: courses, enrollment: enrollment, lessons: lessons, tasks: tasks, submissions: submissions, rank: rank, duels: duels, users: users, hidden: hidden}
}

var (
	_ assistantport.CourseCatalog  = (*AssistantCourses)(nil)
	_ assistantport.ProgressReader = (*AssistantCourses)(nil)
)

func (a *AssistantCourses) isAdmin(ctx context.Context, userID int64) (bool, error) {
	u, err := a.users.GetByID(ctx, userID)
	if err != nil {
		return false, err
	}
	if u == nil {
		return false, apperr.NotFound("пользователь не найден")
	}
	return u.Role() == usersdomain.RoleAdmin, nil
}

func (a *AssistantCourses) SearchCourses(ctx context.Context, actor assistantport.Actor, text string, limit int) ([]assistantport.CourseBrief, int, error) {
	admin, err := a.isAdmin(ctx, actor.UserID)
	if err != nil {
		return nil, 0, err
	}
	var found []*coursesdomain.Course
	if text == "" {
		found, err = a.courses.List(ctx)
	} else {
		found, err = a.courses.Search(ctx, text, admin, limit)
	}
	if err != nil {
		return nil, 0, err
	}
	visible := make([]*coursesdomain.Course, 0, len(found))
	for _, c := range found {
		if admin || c.State() != coursesdomain.StateDraft {
			visible = append(visible, c)
		}
	}
	if limit > 0 && len(visible) > limit {
		visible = visible[:limit]
	}
	briefs, err := a.briefs(ctx, actor.UserID, visible)
	if err != nil {
		return nil, 0, err
	}
	return briefs, len(briefs), nil
}

// briefs — карточки курсов с объёмом и прогрессом пользователя, батчами.
func (a *AssistantCourses) briefs(ctx context.Context, userID int64, list []*coursesdomain.Course) ([]assistantport.CourseBrief, error) {
	ids := make([]int64, len(list))
	for i, c := range list {
		ids[i] = c.ID()
	}
	// Ассистент — наставник студента: считает опубликованные уроки и их задачи.
	lessonCounts, err := a.lessons.CountByCourses(ctx, ids, false)
	if err != nil {
		return nil, err
	}
	taskCounts, err := a.tasks.CountByCourses(ctx, ids)
	if err != nil {
		return nil, err
	}
	hiddenTasks, err := a.hidden.ByCourses(ctx, ids)
	if err != nil {
		return nil, err
	}
	for id, set := range hiddenTasks {
		taskCounts[id] -= len(set)
	}
	progress, err := a.enrollment.ProgressFor(ctx, ids, []int64{userID})
	if err != nil {
		return nil, err
	}
	out := make([]assistantport.CourseBrief, len(list))
	for i, c := range list {
		b := assistantport.CourseBrief{
			ID: c.ID(), Title: c.Title(), Description: c.Description(), Branch: string(c.Type()), State: string(c.State()),
			Lessons: lessonCounts[c.ID()], Tasks: taskCounts[c.ID()],
		}
		if p, ok := progress[c.ID()][userID]; ok {
			b.Enrolled, b.Progress = true, p
		}
		out[i] = b
	}
	return out, nil
}

func (a *AssistantCourses) GetCourse(ctx context.Context, actor assistantport.Actor, id int64) (*assistantport.CourseDetail, error) {
	admin, err := a.isAdmin(ctx, actor.UserID)
	if err != nil {
		return nil, err
	}
	c, err := a.courses.Get(ctx, id)
	if err != nil {
		if ae, ok := apperr.As(err); ok && ae.Kind == apperr.KindNotFound {
			return nil, nil
		}
		return nil, err
	}
	if !admin && c.State() == coursesdomain.StateDraft {
		return nil, nil
	}
	briefs, err := a.briefs(ctx, actor.UserID, []*coursesdomain.Course{c})
	if err != nil {
		return nil, err
	}
	solved, err := a.solvedSet(ctx, actor.UserID)
	if err != nil {
		return nil, err
	}
	lessons, next, err := a.outline(ctx, c.ID(), solved)
	if err != nil {
		return nil, err
	}
	return &assistantport.CourseDetail{CourseBrief: briefs[0], Lessons: lessons, NextLesson: next}, nil
}

func (a *AssistantCourses) solvedSet(ctx context.Context, userID int64) (map[int64]bool, error) {
	ids, err := a.submissions.SolvedTaskIDs(ctx, userID)
	if err != nil {
		return nil, err
	}
	set := make(map[int64]bool, len(ids))
	for _, id := range ids {
		set[id] = true
	}
	return set, nil
}

// outline — оглавление курса с решённым пользователем и урок «продолжить с»:
// первый по порядку урок с задачами, где решено не всё (то же правило, что у
// витрины «Курсы», см. httpserver.fillNextLessons).
func (a *AssistantCourses) outline(ctx context.Context, courseID int64, solved map[int64]bool) ([]assistantport.LessonBrief, *assistantport.LessonBrief, error) {
	lessons, err := a.lessons.ListByCourse(ctx, courseID)
	if err != nil {
		return nil, nil, err
	}
	byLesson, err := a.tasks.IDsGroupedByLesson(ctx, courseID)
	if err != nil {
		return nil, nil, err
	}
	out := make([]assistantport.LessonBrief, 0, len(lessons))
	var next *assistantport.LessonBrief
	for _, l := range lessons {
		if !l.Published() {
			continue
		}
		taskIDs := byLesson[l.ID()]
		passed := 0
		for _, id := range taskIDs {
			if solved[id] {
				passed++
			}
		}
		out = append(out, assistantport.LessonBrief{ID: l.ID(), Title: l.Title(), Tasks: len(taskIDs), Passed: passed})
	}
	idx := slices.IndexFunc(out, func(l assistantport.LessonBrief) bool { return l.Tasks > 0 && l.Passed < l.Tasks })
	if idx >= 0 {
		next = &out[idx]
	}
	return out, next, nil
}

func (a *AssistantCourses) MyProgress(ctx context.Context, actor assistantport.Actor) (*assistantport.Progress, error) {
	rk, err := a.rank.Get(ctx, actor.UserID)
	if err != nil {
		return nil, err
	}
	rating, err := a.duels.Rating(ctx, actor.UserID)
	if err != nil {
		return nil, err
	}
	_, solvedCount, err := a.submissions.DojoPointsAndSolved(ctx, actor.UserID)
	if err != nil {
		return nil, err
	}
	p := &assistantport.Progress{Kyu: rk.Kyu, Points: rk.Points, NextKyuAt: rk.NextThreshold, Solved: solvedCount, DuelRating: rating}
	if d, ok := a.rank.Dan(rating); ok {
		v := d.Dan
		p.Dan = &v
	}

	enrolled, err := a.enrollment.ListByUser(ctx, actor.UserID)
	if err != nil {
		return nil, err
	}
	var solved map[int64]bool
	for _, e := range enrolled {
		cp := assistantport.CourseProgress{CourseID: e.CourseID, Title: e.CourseTitle, Progress: e.Progress}
		// «Продолжить с» — только для курсов в процессе.
		if e.Progress < 100 {
			if solved == nil {
				if solved, err = a.solvedSet(ctx, actor.UserID); err != nil {
					return nil, err
				}
			}
			if _, next, err := a.outline(ctx, e.CourseID, solved); err == nil {
				cp.NextLesson = next
			}
		}
		p.Courses = append(p.Courses, cp)
	}
	return p, nil
}
