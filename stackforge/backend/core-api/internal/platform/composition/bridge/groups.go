package bridge

import (
	"context"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/hiddentasks"
	"time"

	coursesdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/courses/domain"
	enrollmentcommand "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/enrollment/application/command"
	enrollmentquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/enrollment/application/query"
	groupsport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/groups/application/port"
	groupsquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/groups/application/query"
	groupsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/groups/domain"
	lessonsquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/lessons/application/query"
	notificationscommand "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/notifications/application/command"
	notificationsport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/notifications/application/port"
	submissionsquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/submissions/application/query"
	tasksquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/tasks/application/query"
	usersquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/users/application/query"
	usersdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/users/domain"
)

func GroupsCourse(c *coursesdomain.Course) groupsport.Course {
	return groupsport.Course{ID: c.ID(), Title: c.Title(), State: string(c.State()), Platform: c.Platform()}
}

func groupsUser(u *usersdomain.User) groupsport.User {
	return groupsport.User{ID: u.ID(), Nickname: u.Nickname(), FirstName: u.FirstName(), LastName: u.LastName()}
}

// GroupsUsers адаптирует users.query к groupsport.UserReader — обычный
// generic UserReader[T] не отдаёт LastSeenAt (это не часть доменного User,
// см. users, Touch/LastSeenAt), поэтому здесь отдельная небольшая обёртка,
// а не переиспользование Users[T].
type GroupsUsers struct {
	*UserReader[groupsport.User]
	q *usersquery.Service
}

func NewGroupsUsers(q *usersquery.Service) *GroupsUsers {
	return &GroupsUsers{UserReader: Users(q, groupsUser), q: q}
}

func (r *GroupsUsers) GetMany(ctx context.Context, ids []int64) ([]groupsport.User, error) {
	list, err := r.q.GetMany(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make([]groupsport.User, len(list))
	for i, u := range list {
		out[i] = groupsUser(u)
	}
	return out, nil
}

func (r *GroupsUsers) LastSeenAt(ctx context.Context, id int64) (*time.Time, error) {
	return r.q.LastSeenAt(ctx, id)
}

func (r *GroupsUsers) LastSeenAtBatch(ctx context.Context, ids []int64) (map[int64]time.Time, error) {
	return r.q.LastSeenAtBatch(ctx, ids)
}

// GroupsEnrollment — мост enrollment к groupsport.EnrollmentReader: прогресс
// всех записанных на курс (query) и запись участника потока на курс
// (command), в одном порте, потому что groups не различает
// command/query-соседей на своей стороне (см. application/port).
type GroupsEnrollment struct {
	cmd *enrollmentcommand.Service
	qry *enrollmentquery.Service
}

func NewGroupsEnrollment(cmd *enrollmentcommand.Service, qry *enrollmentquery.Service) *GroupsEnrollment {
	return &GroupsEnrollment{cmd: cmd, qry: qry}
}

func (e *GroupsEnrollment) ProgressByCourse(ctx context.Context, courseID int64) (map[int64]int, error) {
	return e.qry.ProgressByCourse(ctx, courseID)
}

func (e *GroupsEnrollment) ProgressFor(ctx context.Context, courseIDs, userIDs []int64) (map[int64]map[int64]int, error) {
	return e.qry.ProgressFor(ctx, courseIDs, userIDs)
}

func (e *GroupsEnrollment) Enroll(ctx context.Context, userID, courseID int64) error {
	_, err := e.cmd.Enroll(ctx, userID, courseID)
	return err
}

// GroupsTasks — мост tasks.query к groupsport.TaskIDsReader.
type GroupsTasks struct {
	q      *tasksquery.Service
	hidden hiddentasks.Finder
}

func NewGroupsTasks(q *tasksquery.Service, hidden hiddentasks.Finder) *GroupsTasks {
	return &GroupsTasks{q: q, hidden: hidden}
}

// ListIDsByCourse — задачи курса без задач уроков-черновиков: потоки,
// ростер и «внимание» считают прогресс по тому, что видят студенты.
func (r *GroupsTasks) ListIDsByCourse(ctx context.Context, courseID int64) ([]int64, error) {
	list, err := r.q.ListByCourse(ctx, courseID)
	if err != nil {
		return nil, err
	}
	hidden, err := r.hidden.ForCourse(ctx, courseID)
	if err != nil {
		return nil, err
	}
	ids := make([]int64, 0, len(list))
	for _, t := range list {
		if !hidden[t.ID()] {
			ids = append(ids, t.ID())
		}
	}
	return ids, nil
}

func (r *GroupsTasks) ListIDsByCourses(ctx context.Context, courseIDs []int64) (map[int64][]int64, error) {
	all, err := r.q.ListIDsByCourses(ctx, courseIDs)
	if err != nil {
		return nil, err
	}
	hidden, err := r.hidden.ByCourses(ctx, courseIDs)
	if err != nil {
		return nil, err
	}
	for courseID, set := range hidden {
		kept := make([]int64, 0, len(all[courseID]))
		for _, id := range all[courseID] {
			if !set[id] {
				kept = append(kept, id)
			}
		}
		all[courseID] = kept
	}
	return all, nil
}

// GroupsSubmissions — мост submissions.query к groupsport.SubmissionsReader.
// Держит также tasks.query — только здесь, чтобы подставить название задачи
// в очередь ручной проверки (submissions его не знает, см.
// submissionsport.PendingReview).
type GroupsSubmissions struct {
	q     *submissionsquery.Service
	tasks *tasksquery.Service
}

func NewGroupsSubmissions(q *submissionsquery.Service, tasks *tasksquery.Service) *GroupsSubmissions {
	return &GroupsSubmissions{q: q, tasks: tasks}
}

func (r *GroupsSubmissions) SolvedCount(ctx context.Context, userID int64, taskIDs []int64) (int, error) {
	return r.q.SolvedCount(ctx, userID, taskIDs)
}

func (r *GroupsSubmissions) StuckOn(ctx context.Context, userID, taskID int64) (*groupsport.StuckTest, error) {
	stuck, err := r.q.StuckOn(ctx, userID, taskID)
	if err != nil || stuck == nil {
		return nil, err
	}
	return &groupsport.StuckTest{Name: stuck.Name, Attempts: stuck.Attempts}, nil
}

func (r *GroupsSubmissions) StuckPairs(ctx context.Context, userIDs, taskIDs []int64) (map[int64][]int64, error) {
	pairs, err := r.q.StuckPairs(ctx, userIDs, taskIDs)
	if err != nil {
		return nil, err
	}
	out := make(map[int64][]int64, len(pairs))
	for _, p := range pairs {
		out[p.UserID] = append(out[p.UserID], p.TaskID)
	}
	return out, nil
}

func (r *GroupsSubmissions) CountPendingReview(ctx context.Context, taskIDs, userIDs []int64) (int, error) {
	return r.q.CountPendingReview(ctx, taskIDs, userIDs)
}

func (r *GroupsSubmissions) ListPendingReview(ctx context.Context, taskIDs, userIDs []int64, limit int, cursor int64) ([]groupsport.PendingSubmission, int, error) {
	pending, total, err := r.q.ListPendingReview(ctx, taskIDs, userIDs, limit, cursor)
	if err != nil {
		return nil, 0, err
	}

	// Названия — только задач этой страницы, не всего курса.
	titles := make(map[int64]string, len(pending))
	if len(pending) > 0 {
		pageTaskIDs := make([]int64, 0, len(pending))
		for _, p := range pending {
			if _, ok := titles[p.TaskID]; !ok {
				titles[p.TaskID] = ""
				pageTaskIDs = append(pageTaskIDs, p.TaskID)
			}
		}
		tasksList, err := r.tasks.GetMany(ctx, pageTaskIDs)
		if err != nil {
			return nil, 0, err
		}
		for _, t := range tasksList {
			titles[t.ID()] = t.Title()
		}
	}

	out := make([]groupsport.PendingSubmission, len(pending))
	for i, p := range pending {
		out[i] = groupsport.PendingSubmission{
			SubmissionID: p.SubmissionID, UserID: p.UserID, TaskID: p.TaskID,
			TaskTitle: titles[p.TaskID], SubmittedAt: p.SubmittedAt,
		}
	}
	return out, total, nil
}

func (r *GroupsSubmissions) ProgressCells(ctx context.Context, userIDs, taskIDs []int64) ([]groupsport.ProgressCell, error) {
	cells, err := r.q.ProgressCells(ctx, userIDs, taskIDs)
	if err != nil {
		return nil, err
	}
	out := make([]groupsport.ProgressCell, len(cells))
	for i, c := range cells {
		out[i] = groupsport.ProgressCell{
			UserID: c.UserID, TaskID: c.TaskID, Attempts: c.Attempts, AttemptsToPass: c.AttemptsToPass,
			FirstAttemptAt: c.FirstAttemptAt, FirstPassedAt: c.FirstPassedAt, InReview: c.InReview,
		}
	}
	return out, nil
}

// GroupsContent — мост lessons.query и tasks.query к
// groupsport.CourseContentReader: разделы и столбцы журнала потока. Очки
// задачи — по сложности, как в додзё (tasksdomain.Difficulty.Points).
type GroupsContent struct {
	lessons *lessonsquery.Service
	tasks   *tasksquery.Service
	hidden  hiddentasks.Finder
}

func NewGroupsContent(lessons *lessonsquery.Service, tasks *tasksquery.Service, hidden hiddentasks.Finder) *GroupsContent {
	return &GroupsContent{lessons: lessons, tasks: tasks, hidden: hidden}
}

func (c *GroupsContent) ListLessons(ctx context.Context, courseID int64) ([]groupsport.Lesson, error) {
	list, err := c.lessons.ListByCourse(ctx, courseID)
	if err != nil {
		return nil, err
	}
	// Журнал и аналитика — о том, что проходят студенты: уроки-черновики и их
	// задачи в столбцы не попадают.
	out := make([]groupsport.Lesson, 0, len(list))
	for _, l := range list {
		if l.Published() {
			out = append(out, groupsport.Lesson{ID: l.ID(), Title: l.Title()})
		}
	}
	return out, nil
}

func (c *GroupsContent) ListTasks(ctx context.Context, courseID int64) ([]groupsport.Task, error) {
	list, err := c.tasks.ListByCourse(ctx, courseID)
	if err != nil {
		return nil, err
	}
	hidden, err := c.hidden.ForCourse(ctx, courseID)
	if err != nil {
		return nil, err
	}
	out := make([]groupsport.Task, 0, len(list))
	for _, t := range list {
		if !hidden[t.ID()] {
			out = append(out, groupsport.Task{ID: t.ID(), Title: t.Title(), LessonID: t.LessonID(), Points: t.Difficulty().Points()})
		}
	}
	return out, nil
}

// GroupsNotifications — мост notifications.Command к groupsport.NotificationSender
// (заметка преподавателя студенту, см. Волна 2, Блок 7). Notify отбрасывает
// само созданное уведомление — groups просит "отправить", не хранит его.
type GroupsNotifications struct {
	cmd *notificationscommand.Service
}

func NewGroupsNotifications(cmd *notificationscommand.Service) *GroupsNotifications {
	return &GroupsNotifications{cmd: cmd}
}

func (n *GroupsNotifications) Notify(ctx context.Context, userID int64, kind, title, body string, link *string, dedupKey string) error {
	_, err := n.cmd.Create(ctx, userID, kind, title, body, link, dedupKey)
	return err
}

// NotificationsReminders — мост groups.query к notificationsport.ReminderAudience:
// получатели напоминания по расписанию потока на момент срабатывания.
type NotificationsReminders struct {
	q *groupsquery.Service
}

func NewNotificationsReminders(q *groupsquery.Service) *NotificationsReminders {
	return &NotificationsReminders{q: q}
}

func (r *NotificationsReminders) Audience(ctx context.Context, groupID, lessonID int64, kind string, at time.Time) (*notificationsport.ReminderTargets, error) {
	a, err := r.q.ReminderAudience(ctx, groupsdomain.ReminderDue{GroupID: groupID, LessonID: lessonID, Kind: groupsdomain.ReminderKind(kind), At: at})
	if err != nil || a == nil {
		return nil, err
	}
	return &notificationsport.ReminderTargets{GroupName: a.GroupName, CourseID: a.CourseID, LessonTitle: a.LessonTitle, UserIDs: a.UserIDs}, nil
}
