package bridge

import (
	"context"

	coursesdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/courses/domain"
	enrollmentquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/enrollment/application/query"
	reviewsport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/reviews/application/port"
	usersquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/users/application/query"
)

// ReviewsCourse переводит курс в локальный тип reviews: нужно лишь, платформенный ли он.
func ReviewsCourse(c *coursesdomain.Course) reviewsport.Course {
	return reviewsport.Course{Platform: c.Platform()}
}

// ReviewsEnrollment — мост enrollment.query к reviewsport.EnrollmentReader.
type ReviewsEnrollment struct {
	q *enrollmentquery.Service
}

func NewReviewsEnrollment(q *enrollmentquery.Service) *ReviewsEnrollment {
	return &ReviewsEnrollment{q: q}
}

func (r *ReviewsEnrollment) Progress(ctx context.Context, userID, courseID int64) (bool, int, error) {
	e, err := r.q.Get(ctx, userID, courseID)
	if err != nil || e == nil {
		return false, 0, err
	}
	return true, e.Progress().Int(), nil
}

// ReviewsUsers — мост users.query к reviewsport.UserReader.
type ReviewsUsers struct {
	q *usersquery.Service
}

func NewReviewsUsers(q *usersquery.Service) *ReviewsUsers { return &ReviewsUsers{q: q} }

func (r *ReviewsUsers) GetMany(ctx context.Context, ids []int64) ([]*reviewsport.User, error) {
	list, err := r.q.GetMany(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make([]*reviewsport.User, len(list))
	for i, u := range list {
		out[i] = &reviewsport.User{ID: u.ID(), Nickname: u.Nickname(), FirstName: u.FirstName(), LastName: u.LastName()}
	}
	return out, nil
}
