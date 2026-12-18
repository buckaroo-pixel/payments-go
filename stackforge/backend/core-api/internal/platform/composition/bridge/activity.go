package bridge

import (
	"context"

	activityport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/activity/application/port"
	lessonsquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/lessons/application/query"
	rankquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/rank/application/query"
	submissionsquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/submissions/application/query"
	tasksquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/tasks/application/query"
)

// ActivityTasks — мост tasks.query к activityport.TaskReader.
type ActivityTasks struct {
	q *tasksquery.Service
}

func NewActivityTasks(q *tasksquery.Service) *ActivityTasks { return &ActivityTasks{q: q} }

func (r *ActivityTasks) Get(ctx context.Context, id int64) (*activityport.Task, error) {
	t, err := r.q.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	return &activityport.Task{ID: t.ID(), Title: t.Title(), LessonID: t.LessonID(), Points: t.Difficulty().Points()}, nil
}

// ActivityLessons — мост lessons.query+tasks.query к activityport.LessonReader:
// название урока и id всех его задач разом ("закрыт ли урок") — держит оба
// соседа, потому что ни один из них не должен знать про activity (см.
// package doc в internal/platform/composition/bridge).
type ActivityLessons struct {
	lessons *lessonsquery.Service
	tasks   *tasksquery.Service
}

func NewActivityLessons(lessons *lessonsquery.Service, tasks *tasksquery.Service) *ActivityLessons {
	return &ActivityLessons{lessons: lessons, tasks: tasks}
}

func (r *ActivityLessons) Get(ctx context.Context, id int64) (*activityport.Lesson, error) {
	l, err := r.lessons.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	tasksList, err := r.tasks.ListByLesson(ctx, id)
	if err != nil {
		return nil, err
	}
	ids := make([]int64, len(tasksList))
	for i, t := range tasksList {
		ids[i] = t.ID()
	}
	return &activityport.Lesson{ID: l.ID(), Title: l.Title(), TaskIDs: ids}, nil
}

// ActivitySubmissions — мост submissions.query к activityport.SubmissionsReader.
type ActivitySubmissions struct {
	q *submissionsquery.Service
}

func NewActivitySubmissions(q *submissionsquery.Service) *ActivitySubmissions {
	return &ActivitySubmissions{q: q}
}

func (r *ActivitySubmissions) FirstPassedSubmissionIDs(ctx context.Context, userID int64, taskIDs []int64) (map[int64]int64, error) {
	return r.q.FirstPassedSubmissionIDs(ctx, userID, taskIDs)
}

func (r *ActivitySubmissions) DojoPoints(ctx context.Context, userID int64) (int, error) {
	return r.q.DojoPoints(ctx, userID)
}

// ActivityRank — мост rank.query к activityport.RankReader.
type ActivityRank struct {
	q *rankquery.Service
}

func NewActivityRank(q *rankquery.Service) *ActivityRank { return &ActivityRank{q: q} }

func (r *ActivityRank) Kyu(ctx context.Context, userID int64) (int, error) {
	rk, err := r.q.Get(ctx, userID)
	if err != nil {
		return 0, err
	}
	return rk.Kyu, nil
}

func (r *ActivityRank) Dan(rating int) (int, bool) {
	dan, ok := r.q.Dan(rating)
	return dan.Dan, ok
}

// duelsquery.Service удовлетворяет activityport.DuelRatingReader структурно
// (метод Rating) — отдельного моста не нужно, тот же приём, что и у
// duelshttp.RatingReader (см. composition.go).
