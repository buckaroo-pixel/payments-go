// Package query — операции groups, которые только читают: список/деталь,
// сводка потока, ростер студентов с колонкой "внимание", очередь ручной
// проверки. Ростер/сводка/очередь — составные read-модели поверх
// courses/users/enrollment/tasks/submissions, поэтому определены здесь, не
// в adapters/in/http (сборка read-модели и есть работа query).
package query

import (
	"context"
	"sort"
	"time"

	groupsport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/groups/application/port"
	groupsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/groups/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
)

type Service struct {
	repo        groupsport.Repository
	courses     groupsport.CourseReader
	users       groupsport.UserReader
	enrollments groupsport.EnrollmentReader
	tasks       groupsport.TaskIDsReader
	submissions groupsport.SubmissionsReader
	content     groupsport.CourseContentReader
}

func NewService(
	repo groupsport.Repository, coursesReader groupsport.CourseReader, usersReader groupsport.UserReader,
	enrollmentReader groupsport.EnrollmentReader, tasksReader groupsport.TaskIDsReader, submissionsReader groupsport.SubmissionsReader,
	contentReader groupsport.CourseContentReader,
) *Service {
	return &Service{repo: repo, courses: coursesReader, users: usersReader, enrollments: enrollmentReader, tasks: tasksReader, submissions: submissionsReader, content: contentReader}
}

// authorize — свой поток (owner) или admin; общая проверка для всех
// read-методов ниже, которые не должны быть видны чужому учителю.
func (s *Service) authorize(g *groupsdomain.Group, actorID int64, actorIsAdmin bool) error {
	if actorIsAdmin || g.IsOwnedBy(actorID) {
		return nil
	}
	return apperr.Forbidden("это не ваш поток")
}

func (s *Service) Get(ctx context.Context, actorID int64, actorIsAdmin bool, id int64) (*groupsdomain.Group, error) {
	g, err := s.repo.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if g == nil {
		return nil, apperr.NotFound("поток не найден")
	}
	if err := s.authorize(g, actorID, actorIsAdmin); err != nil {
		return nil, err
	}
	return g, nil
}

// List — свои потоки (teacher) или все, с фильтром по вузу (admin), целиком.
// institution игнорируется для teacher — тот и так видит только свои.
// Нужен сводным экранам admin, которые считают по всем потокам сразу;
// HTTP-список GET /groups ходит в ListPage.
func (s *Service) List(ctx context.Context, actorID int64, actorIsAdmin bool, institution string) ([]*groupsdomain.Group, error) {
	if actorIsAdmin {
		return s.repo.ListAll(ctx, institution)
	}
	return s.repo.ListByOwner(ctx, actorID)
}

// ListPage — то же, что List, страницей: в порядке заведения (id ASC,
// курсор — id последнего на предыдущей странице), с общим числом. Контракт
// один для обеих ролей — у преподавателя потоков обычно несколько, и
// страница просто оказывается единственной.
//
// Фильтр: у преподавателя вуз игнорируется (потоки и так только свои), поиск
// по названию и курс работают у обеих ролей.
func (s *Service) ListPage(ctx context.Context, actorID int64, actorIsAdmin bool, f groupsport.ListFilter, limit int, cursor int64) ([]*groupsdomain.Group, int, error) {
	if actorIsAdmin {
		return s.repo.ListAllPage(ctx, f, limit, cursor)
	}
	f.Institution = ""
	return s.repo.ListByOwnerPage(ctx, actorID, f, limit, cursor)
}

// TeacherStudentIDs — студенты, состоящие в потоках преподавателя; courseID
// != nil сужает до потоков этого курса. Нужен составному слою httpserver:
// преподаватель видит и оценивает только своих студентов. owns — есть ли у
// преподавателя хотя бы один такой поток (поток без участников тоже считается).
func (s *Service) TeacherStudentIDs(ctx context.Context, teacherID int64, courseID *int64) (ids []int64, owns bool, err error) {
	groups, err := s.repo.ListByOwner(ctx, teacherID)
	if err != nil {
		return nil, false, err
	}
	groupIDs := make([]int64, 0, len(groups))
	for _, g := range groups {
		if courseID == nil || g.CourseID() == *courseID {
			groupIDs = append(groupIDs, g.ID())
		}
	}
	if len(groupIDs) == 0 {
		return []int64{}, false, nil
	}
	byGroup, err := s.repo.ListMemberIDsByGroups(ctx, groupIDs)
	if err != nil {
		return nil, false, err
	}
	seen := make(map[int64]struct{})
	ids = make([]int64, 0)
	for _, members := range byGroup {
		for _, id := range members {
			if _, dup := seen[id]; !dup {
				seen[id] = struct{}{}
				ids = append(ids, id)
			}
		}
	}
	return ids, true, nil
}

// Peers — все, с кем userID делит хотя бы один поток, включая самого
// userID — без проверки прав: каждый сам себе может спросить "с кем я
// в одном потоке" (фильтр "моя группа" в лидерборде).
func (s *Service) Peers(ctx context.Context, userID int64) ([]int64, error) {
	return s.repo.ListPeerUserIDs(ctx, userID)
}

// Summary — средний прогресс, всего сдано, сколько на ручной проверке.
type Summary struct {
	MemberCount     int
	AverageProgress int
	SolvedTotal     int
	InReviewCount   int
}

func (s *Service) Summary(ctx context.Context, actorID int64, actorIsAdmin bool, groupID int64) (*Summary, error) {
	g, err := s.Get(ctx, actorID, actorIsAdmin, groupID)
	if err != nil {
		return nil, err
	}

	memberIDs, err := s.repo.ListMemberIDs(ctx, groupID)
	if err != nil {
		return nil, err
	}
	taskIDs, err := s.tasks.ListIDsByCourse(ctx, g.CourseID())
	if err != nil {
		return nil, err
	}
	progress, err := s.enrollments.ProgressByCourse(ctx, g.CourseID())
	if err != nil {
		return nil, err
	}
	inReview, err := s.submissions.CountPendingReview(ctx, taskIDs, memberIDs)
	if err != nil {
		return nil, err
	}

	sum := &Summary{MemberCount: len(memberIDs), InReviewCount: inReview}
	progressSum := 0
	for _, id := range memberIDs {
		progressSum += progress[id]
		solved, err := s.submissions.SolvedCount(ctx, id, taskIDs)
		if err != nil {
			return nil, err
		}
		sum.SolvedTotal += solved
	}
	if len(memberIDs) > 0 {
		sum.AverageProgress = progressSum / len(memberIDs)
	}
	return sum, nil
}

// Attention — почему студент требует внимания учителя; nil-тип (ни то, ни
// другое) значит "идёт по плану".
type Attention struct {
	// Kind — "stuck_test" или "inactive".
	Kind     string
	TestName string
	Attempts int
	Days     int
	// TaskID — только у stuck_test: задача, на которой застрял студент, для
	// ссылки "посмотреть попытки" (тот же экран, что и очередь проверки, с
	// фильтром по студенту — см. submissions, ListByTask). У inactive нет
	// конкретной задачи — там нечего открывать, 0.
	TaskID int64
}

// RosterEntry — студент потока вместе с прогрессом и колонкой "внимание".
type RosterEntry struct {
	UserID      int64
	Nickname    string
	ProgressPct int
	SolvedCount int
	Attention   *Attention
}

// inactiveAfter — порог "не заходил" для колонки "внимание". Константа, не
// параметр — тот же приём, что и submissionsdomain.StuckStreak. Неделя, не
// сутки: короткий порог означал бы ложную тревогу на каждом студенте,
// который просто не открывал курс в выходные.
const inactiveAfter = 7 * 24 * time.Hour

func (s *Service) Roster(ctx context.Context, actorID int64, actorIsAdmin bool, groupID int64) ([]RosterEntry, error) {
	g, err := s.Get(ctx, actorID, actorIsAdmin, groupID)
	if err != nil {
		return nil, err
	}

	memberIDs, err := s.repo.ListMemberIDs(ctx, groupID)
	if err != nil {
		return nil, err
	}
	taskIDs, err := s.tasks.ListIDsByCourse(ctx, g.CourseID())
	if err != nil {
		return nil, err
	}
	progress, err := s.enrollments.ProgressByCourse(ctx, g.CourseID())
	if err != nil {
		return nil, err
	}

	roster := make([]RosterEntry, len(memberIDs))
	for i, userID := range memberIDs {
		entry := RosterEntry{UserID: userID, ProgressPct: progress[userID]}

		if u, err := s.users.GetByID(ctx, userID); err == nil && u != nil {
			entry.Nickname = u.Nickname
		}
		if solved, err := s.submissions.SolvedCount(ctx, userID, taskIDs); err == nil {
			entry.SolvedCount = solved
		}

		entry.Attention = s.attentionFor(ctx, userID, entry.ProgressPct, taskIDs)
		roster[i] = entry
	}
	sortRosterByNeed(roster)
	return roster, nil
}

// sortRosterByNeed — порядок ростера сам по себе есть продуктовое решение
// экрана "Группа": сверху те, кому нужен учитель, а не алфавит/прогресс.
// Внутри "внимания" — сначала застревание на конкретном тесте (понятнее,
// что делать) перед просто неактивностью; остальные — по возрастанию
// прогресса (кто дальше от завершения, тот выше). Считается на бэкенде, не
// на фронте — тот же приём, что и sort=level у /tasks в Шаге 2.
func sortRosterByNeed(roster []RosterEntry) {
	rank := func(e RosterEntry) int {
		switch {
		case e.Attention == nil:
			return 2
		case e.Attention.Kind == "stuck_test":
			return 0
		default:
			return 1
		}
	}
	sort.SliceStable(roster, func(i, j int) bool {
		ri, rj := rank(roster[i]), rank(roster[j])
		if ri != rj {
			return ri < rj
		}
		if ri == 2 {
			return roster[i].ProgressPct < roster[j].ProgressPct
		}
		return false
	})
}

// attentionFor — сначала неактивность (дешёвый единственный запрос), потом
// перебор задач курса на застревание (см. package doc про O(участники×задачи)
// у SubmissionsReader.StuckOn). Ошибки узких чтений здесь не роняют весь
// ростер — студент просто остаётся без "внимания" в этой попытке.
//
// Неактивность не считается у тех, кто уже прошёл курс на 100% — там
// студенту просто больше нечего открывать, это не тревожный сигнал.
func (s *Service) attentionFor(ctx context.Context, userID int64, progressPct int, taskIDs []int64) *Attention {
	if progressPct < 100 {
		if lastSeen, err := s.users.LastSeenAt(ctx, userID); err == nil && lastSeen != nil {
			if d, inactive := inactiveFor(progressPct, *lastSeen, time.Now()); inactive {
				return &Attention{Kind: "inactive", Days: int(d.Hours() / 24)}
			}
		}
	}
	for _, taskID := range taskIDs {
		stuck, err := s.submissions.StuckOn(ctx, userID, taskID)
		if err != nil || stuck == nil {
			continue
		}
		return &Attention{Kind: "stuck_test", TestName: stuck.Name, Attempts: stuck.Attempts, TaskID: taskID}
	}
	return nil
}

// inactiveFor — правило «не заходил»: дольше inactiveAfter и курс ещё не
// пройден целиком. Одно на ростер и на сводку потоков (Digests).
func inactiveFor(progressPct int, lastSeen, now time.Time) (time.Duration, bool) {
	d := now.Sub(lastSeen)
	return d, progressPct < 100 && d > inactiveAfter
}

// ListAllPage — страница всех потоков (обзор мастерской), по убыванию id,
// и их общее число. Только для того, кому видны все потоки (admin или
// контент-менеджер — проверяет маршрут).
func (s *Service) ListAllPage(ctx context.Context, limit int, cursor int64) ([]*groupsdomain.Group, int, error) {
	return s.repo.ListAllNewestPage(ctx, limit, cursor)
}

// CountInstitutions — сколько разных вузов среди всех потоков.
func (s *Service) CountInstitutions(ctx context.Context) (int, error) {
	return s.repo.CountInstitutions(ctx)
}

// Digest — две цифры потока для обзора мастерской: средний прогресс (как
// Summary.AverageProgress) и сколько участников требуют внимания (как
// число строк Roster с непустым Attention).
type Digest struct {
	AverageProgress int
	AttentionCount  int
}

// Digests — Digest для набора потоков разом: фиксированное число batch-
// запросов (участники, задачи курсов, прогресс, последний вход, застревание)
// на весь набор, а не Summary+Roster на каждый поток с запросами на каждого
// участника и каждую задачу. Правила те же, что у Roster/Summary:
// участник требует внимания, если не заходил (inactiveFor) или застрял
// хотя бы на одной задаче курса потока.
func (s *Service) Digests(ctx context.Context, actorID int64, actorIsAdmin bool, groups []*groupsdomain.Group) (map[int64]Digest, error) {
	result := make(map[int64]Digest, len(groups))
	if len(groups) == 0 {
		return result, nil
	}
	groupIDs := make([]int64, len(groups))
	courseSet := make(map[int64]struct{}, len(groups))
	for i, g := range groups {
		if err := s.authorize(g, actorID, actorIsAdmin); err != nil {
			return nil, err
		}
		groupIDs[i] = g.ID()
		courseSet[g.CourseID()] = struct{}{}
	}
	courseIDs := make([]int64, 0, len(courseSet))
	for id := range courseSet {
		courseIDs = append(courseIDs, id)
	}

	members, err := s.repo.ListMemberIDsByGroups(ctx, groupIDs)
	if err != nil {
		return nil, err
	}
	userSet := make(map[int64]struct{})
	for _, ids := range members {
		for _, id := range ids {
			userSet[id] = struct{}{}
		}
	}
	userIDs := make([]int64, 0, len(userSet))
	for id := range userSet {
		userIDs = append(userIDs, id)
	}

	taskIDsByCourse, err := s.tasks.ListIDsByCourses(ctx, courseIDs)
	if err != nil {
		return nil, err
	}
	courseOfTask := make(map[int64]int64)
	allTaskIDs := make([]int64, 0)
	for courseID, ids := range taskIDsByCourse {
		for _, id := range ids {
			courseOfTask[id] = courseID
			allTaskIDs = append(allTaskIDs, id)
		}
	}

	progress, err := s.enrollments.ProgressFor(ctx, courseIDs, userIDs)
	if err != nil {
		return nil, err
	}
	lastSeen, err := s.users.LastSeenAtBatch(ctx, userIDs)
	if err != nil {
		return nil, err
	}
	stuck, err := s.submissions.StuckPairs(ctx, userIDs, allTaskIDs)
	if err != nil {
		return nil, err
	}
	// stuckCourses — на каких курсах участник застрял хотя бы на одной
	// задаче: застревание засчитывается потоку, только если задача из его
	// курса (участник может быть в потоках разных курсов).
	stuckCourses := make(map[int64]map[int64]bool, len(stuck))
	for userID, taskIDs := range stuck {
		for _, taskID := range taskIDs {
			courseID, ok := courseOfTask[taskID]
			if !ok {
				continue
			}
			if stuckCourses[userID] == nil {
				stuckCourses[userID] = make(map[int64]bool)
			}
			stuckCourses[userID][courseID] = true
		}
	}

	now := time.Now()
	for _, g := range groups {
		ids := members[g.ID()]
		var d Digest
		progressSum := 0
		for _, userID := range ids {
			p := progress[g.CourseID()][userID]
			progressSum += p
			attention := stuckCourses[userID][g.CourseID()]
			if seen, ok := lastSeen[userID]; ok && !attention {
				_, attention = inactiveFor(p, seen, now)
			}
			if attention {
				d.AttentionCount++
			}
		}
		if len(ids) > 0 {
			d.AverageProgress = progressSum / len(ids)
		}
		result[g.ID()] = d
	}
	return result, nil
}

// ReviewQueue — страница сабмитов потока, ждущих ручной проверки (старые
// первыми, курсор — id сабмита), и их общее число. До участников потока
// очередь сужает сам SQL-запрос, а не фильтр после загрузки очереди всего
// курса.
func (s *Service) ReviewQueue(ctx context.Context, actorID int64, actorIsAdmin bool, groupID int64, limit int, cursor int64) ([]groupsport.PendingSubmission, int, error) {
	g, err := s.Get(ctx, actorID, actorIsAdmin, groupID)
	if err != nil {
		return nil, 0, err
	}
	memberIDs, err := s.repo.ListMemberIDs(ctx, groupID)
	if err != nil {
		return nil, 0, err
	}
	taskIDs, err := s.tasks.ListIDsByCourse(ctx, g.CourseID())
	if err != nil {
		return nil, 0, err
	}
	return s.submissions.ListPendingReview(ctx, taskIDs, memberIDs, limit, cursor)
}
