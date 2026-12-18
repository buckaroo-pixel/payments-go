package bridge

import (
	"context"

	crport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/courserequests/application/port"
	coursesquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/courses/application/query"
	groupsquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/groups/application/query"
	usersquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/users/application/query"
)

// CourseRequestsGroups — groups.query как crport.GroupReader. Авторизацию
// "свой поток" courserequests делает сам, поэтому читаем как admin.
type CourseRequestsGroups struct{ q *groupsquery.Service }

func NewCourseRequestsGroups(q *groupsquery.Service) *CourseRequestsGroups {
	return &CourseRequestsGroups{q: q}
}

func (r *CourseRequestsGroups) Get(ctx context.Context, id int64) (*crport.Group, error) {
	g, err := r.q.Get(ctx, 0, true, id)
	if err != nil {
		return nil, err
	}
	return &crport.Group{ID: g.ID(), Name: g.Name(), CourseID: g.CourseID(), OwnerID: g.OwnerID()}, nil
}

type CourseRequestsCourses struct{ q *coursesquery.Service }

func NewCourseRequestsCourses(q *coursesquery.Service) *CourseRequestsCourses {
	return &CourseRequestsCourses{q: q}
}

func (r *CourseRequestsCourses) Title(ctx context.Context, id int64) (string, error) {
	c, err := r.q.Get(ctx, id)
	if err != nil {
		return "", err
	}
	return c.Title(), nil
}

type CourseRequestsUsers struct{ q *usersquery.Service }

func NewCourseRequestsUsers(q *usersquery.Service) *CourseRequestsUsers {
	return &CourseRequestsUsers{q: q}
}

func (r *CourseRequestsUsers) Nickname(ctx context.Context, id int64) (string, error) {
	u, err := r.q.GetByID(ctx, id)
	if err != nil || u == nil {
		return "", err
	}
	return u.Nickname(), nil
}
