// Package bridge — мосты между модулями: единственное место, где один модуль
// видит другой. Каждый мост адаптирует сервис модуля-владельца к порту
// модуля-потребителя, переводя чужой доменный тип в локальный тип порта.
package bridge

import (
	"context"

	coursesquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/courses/application/query"
	coursesdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/courses/domain"
	enrollmentport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/enrollment/application/port"
	invitesport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/invites/application/port"
	leaderboardport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/leaderboard/application/port"
	lessonsport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/lessons/application/port"
	notificationsport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/notifications/application/port"
	tasksport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/tasks/application/port"
	tasksquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/tasks/application/query"
	tasksdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/tasks/domain"
)

// CourseReader адаптирует courses.query к порту CourseReader потребителя:
// T — локальный тип курса потребителя, conv переводит в него доменный курс.
type CourseReader[T any] struct {
	q    *coursesquery.Service
	conv func(*coursesdomain.Course) T
}

// Courses строит мост курсов для потребителя с локальным типом T.
func Courses[T any](q *coursesquery.Service, conv func(*coursesdomain.Course) T) *CourseReader[T] {
	return &CourseReader[T]{q: q, conv: conv}
}

// Get возвращает курс в локальном типе потребителя; ошибки (в том числе
// NotFound) проходят как есть.
func (r *CourseReader[T]) Get(ctx context.Context, id int64) (*T, error) {
	c, err := r.q.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	v := r.conv(c)
	return &v, nil
}

func EnrollmentCourse(c *coursesdomain.Course) enrollmentport.Course {
	return enrollmentport.Course{Slug: c.Slug().String(), Title: c.Title(), Type: string(c.Type())}
}

func InvitesCourse(c *coursesdomain.Course) invitesport.Course {
	return invitesport.Course{Title: c.Title()}
}

func LeaderboardCourse(c *coursesdomain.Course) leaderboardport.Course {
	return leaderboardport.Course{ID: c.ID()}
}

func LessonsCourse(c *coursesdomain.Course) lessonsport.Course {
	return lessonsport.Course{ID: c.ID()}
}

func NotificationsCourse(c *coursesdomain.Course) notificationsport.Course {
	return notificationsport.Course{Title: c.Title()}
}

func TasksCourse(c *coursesdomain.Course) tasksport.Course {
	return tasksport.Course{Type: tasksdomain.Type(c.Type()), Platform: c.Platform()}
}

// CoursesContentGuard — мост tasks.query к coursesport.ContentGuard: сколько задач
// курса проверяются вручную.
type CoursesContentGuard struct {
	q *tasksquery.Service
}

func NewCoursesContentGuard(q *tasksquery.Service) *CoursesContentGuard {
	return &CoursesContentGuard{q: q}
}

func (g *CoursesContentGuard) ManualCheckTasks(ctx context.Context, courseID int64) (int, error) {
	return g.q.CountManualByCourse(ctx, courseID)
}
