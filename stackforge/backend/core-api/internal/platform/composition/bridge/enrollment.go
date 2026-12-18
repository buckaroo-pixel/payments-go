package bridge

import (
	"context"

	enrollmentcommand "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/enrollment/application/command"
)

// Enrollment — мост enrollment.command к портам invites (записать на курс) и
// submissions (пересчитать прогресс): потребителям нужен только факт успеха,
// агрегат Enrollment наружу не отдаётся.
type Enrollment struct {
	c *enrollmentcommand.Service
}

func NewEnrollment(c *enrollmentcommand.Service) *Enrollment { return &Enrollment{c: c} }

func (e *Enrollment) Enroll(ctx context.Context, userID, courseID int64) error {
	_, err := e.c.Enroll(ctx, userID, courseID)
	return err
}

func (e *Enrollment) RecomputeProgress(ctx context.Context, userID, courseID int64, passedTasks, totalTasks int) error {
	_, err := e.c.RecomputeProgress(ctx, userID, courseID, passedTasks, totalTasks)
	return err
}
