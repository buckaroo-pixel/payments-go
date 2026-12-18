package query

import (
	"context"
	"time"

	groupsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/groups/domain"
)

// JournalView — журнал потока вместе с тем, что нужно его шапке и
// ведомости: поток и курс.
type JournalView struct {
	Group       *groupsdomain.Group
	CourseTitle string
	Journal     groupsdomain.Journal
	// Cells — сырые ячейки (для аналитики: медианы попыток и времени).
	Cells []groupsdomain.CellInput
}

// Journal — журнал «участник × задача курса» своего потока (или любого —
// admin). Правила статуса, порядок столбцов и строк — groupsdomain.
func (s *Service) Journal(ctx context.Context, actorID int64, actorIsAdmin bool, groupID int64) (*JournalView, error) {
	g, err := s.Get(ctx, actorID, actorIsAdmin, groupID)
	if err != nil {
		return nil, err
	}
	course, err := s.courses.Get(ctx, g.CourseID())
	if err != nil {
		return nil, err
	}
	memberIDs, err := s.repo.ListMemberIDs(ctx, groupID)
	if err != nil {
		return nil, err
	}
	users, err := s.users.GetMany(ctx, memberIDs)
	if err != nil {
		return nil, err
	}
	lessons, err := s.content.ListLessons(ctx, g.CourseID())
	if err != nil {
		return nil, err
	}
	tasks, err := s.content.ListTasks(ctx, g.CourseID())
	if err != nil {
		return nil, err
	}
	taskIDs := make([]int64, len(tasks))
	for i, t := range tasks {
		taskIDs[i] = t.ID
	}
	cells, err := s.submissions.ProgressCells(ctx, memberIDs, taskIDs)
	if err != nil {
		return nil, err
	}
	progress, err := s.enrollments.ProgressFor(ctx, []int64{g.CourseID()}, memberIDs)
	if err != nil {
		return nil, err
	}
	scheduleEntries, err := s.repo.ListSchedule(ctx, groupID)
	if err != nil {
		return nil, err
	}
	schedule := make(map[int64]groupsdomain.ScheduleEntry, len(scheduleEntries))
	for _, e := range scheduleEntries {
		schedule[e.LessonID] = e
	}

	jl := make([]groupsdomain.JournalLesson, len(lessons))
	for i, l := range lessons {
		jl[i] = groupsdomain.JournalLesson{ID: l.ID, Title: l.Title}
	}
	jt := make([]groupsdomain.JournalTask, len(tasks))
	for i, t := range tasks {
		jt[i] = groupsdomain.JournalTask{ID: t.ID, Title: t.Title, LessonID: t.LessonID, Points: t.Points}
	}
	students := make([]groupsdomain.Student, len(users))
	for i, u := range users {
		students[i] = groupsdomain.Student{UserID: u.ID, Nickname: u.Nickname, FirstName: u.FirstName, LastName: u.LastName}
	}
	in := make([]groupsdomain.CellInput, len(cells))
	for i, c := range cells {
		in[i] = groupsdomain.CellInput{
			UserID: c.UserID, TaskID: c.TaskID, Attempts: c.Attempts, AttemptsToPass: c.AttemptsToPass,
			FirstAttemptAt: c.FirstAttemptAt, FirstPassedAt: c.FirstPassedAt, InReview: c.InReview,
		}
	}

	courseTitle := ""
	if course != nil {
		courseTitle = course.Title
	}
	return &JournalView{
		Group:       g,
		CourseTitle: courseTitle,
		Journal:     groupsdomain.BuildJournal(jl, jt, students, in, progress[g.CourseID()], schedule, time.Now()),
		Cells:       in,
	}, nil
}

// Analytics — аналитика потока по курсу: те же данные, что у журнала.
func (s *Service) Analytics(ctx context.Context, actorID int64, actorIsAdmin bool, groupID int64) (*JournalView, groupsdomain.Analytics, error) {
	v, err := s.Journal(ctx, actorID, actorIsAdmin, groupID)
	if err != nil {
		return nil, groupsdomain.Analytics{}, err
	}
	return v, groupsdomain.BuildAnalytics(v.Journal, v.Cells, time.Now()), nil
}
