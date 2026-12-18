package bridge

import (
	"context"

	lessonsquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/lessons/application/query"
	tasksport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/tasks/application/port"
)

// TasksLessons — мост lessons.query к tasksport.LessonReader.
type TasksLessons struct {
	q *lessonsquery.Service
}

func NewTasksLessons(q *lessonsquery.Service) *TasksLessons { return &TasksLessons{q: q} }

func (r *TasksLessons) Get(ctx context.Context, id int64) (*tasksport.Lesson, error) {
	l, err := r.q.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	return &tasksport.Lesson{CourseID: l.CourseID()}, nil
}
