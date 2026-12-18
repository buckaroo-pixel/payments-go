package query

import (
	"context"
	"time"

	groupsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/groups/domain"
)

// ScheduleLesson — урок курса в расписании потока: у урока без дат OpensAt и DueAt пусты.
type ScheduleLesson struct {
	LessonID int64
	Title    string
	OpensAt  *time.Time
	DueAt    *time.Time
}

// ScheduleView — расписание потока: все опубликованные уроки курса в порядке
// курса, с датами там, где они заданы.
type ScheduleView struct {
	Group   *groupsdomain.Group
	Lessons []ScheduleLesson
}

// Schedule — расписание потока (владелец потока или admin) для экрана редактора.
func (s *Service) Schedule(ctx context.Context, actorID int64, actorIsAdmin bool, groupID int64) (*ScheduleView, error) {
	g, err := s.Get(ctx, actorID, actorIsAdmin, groupID)
	if err != nil {
		return nil, err
	}
	lessons, err := s.content.ListLessons(ctx, g.CourseID())
	if err != nil {
		return nil, err
	}
	entries, err := s.repo.ListSchedule(ctx, groupID)
	if err != nil {
		return nil, err
	}
	byLesson := make(map[int64]groupsdomain.ScheduleEntry, len(entries))
	for _, e := range entries {
		byLesson[e.LessonID] = e
	}
	view := &ScheduleView{Group: g, Lessons: make([]ScheduleLesson, len(lessons))}
	for i, l := range lessons {
		e := byLesson[l.ID]
		view.Lessons[i] = ScheduleLesson{LessonID: l.ID, Title: l.Title, OpensAt: e.OpensAt, DueAt: e.DueAt}
	}
	return view, nil
}

// ScheduleForUser — расписание потока, в котором студент учится на курсе, по
// урокам; нет потока или расписания — пустая карта. Читают составные экраны
// студента (оглавление курса): расписание — подсказки, доступ к урокам не меняет.
func (s *Service) ScheduleForUser(ctx context.Context, userID, courseID int64) (map[int64]groupsdomain.ScheduleEntry, error) {
	entries, err := s.repo.ListScheduleForUser(ctx, userID, courseID)
	if err != nil {
		return nil, err
	}
	out := make(map[int64]groupsdomain.ScheduleEntry, len(entries))
	for _, e := range entries {
		out[e.LessonID] = e
	}
	return out, nil
}

// ReminderAudience — кому и о чём напомнить при срабатывании напоминания.
type ReminderAudience struct {
	GroupName   string
	CourseID    int64
	LessonTitle string
	UserIDs     []int64
}

// sameMoment — совпадение моментов расписания с точностью до миллисекунды (база
// хранит микросекунды, JSON — наносекунды).
func sameMoment(a, b *time.Time) bool {
	return a != nil && b != nil && a.Truncate(time.Millisecond).Equal(b.Truncate(time.Millisecond))
}

// ReminderAudience определяет получателей напоминания на момент его срабатывания.
// Возвращает nil, если напоминать уже не о чем: поток удалён, расписание урока с тех
// пор изменилось (момент не совпал — напоминание устарело, актуальное поставлено
// отдельно), урок скрыт или удалён, получателей нет. «Открылся» — всем участникам
// потока; «срок скоро» — тем, кто к этому времени не сдал все задачи урока (у урока
// без задач — никому). Правила одни на любой канал доставки (колокольчик, письма).
func (s *Service) ReminderAudience(ctx context.Context, due groupsdomain.ReminderDue) (*ReminderAudience, error) {
	g, err := s.repo.FindByID(ctx, due.GroupID)
	if err != nil || g == nil {
		return nil, err
	}
	entries, err := s.repo.ListSchedule(ctx, due.GroupID)
	if err != nil {
		return nil, err
	}
	var entry *groupsdomain.ScheduleEntry
	for i := range entries {
		if entries[i].LessonID == due.LessonID {
			entry = &entries[i]
		}
	}
	if entry == nil {
		return nil, nil
	}
	current := entry.OpensAt
	if due.Kind == groupsdomain.ReminderDueSoon {
		current = entry.DueAt
	}
	if !sameMoment(current, &due.At) {
		return nil, nil
	}

	lessons, err := s.content.ListLessons(ctx, g.CourseID())
	if err != nil {
		return nil, err
	}
	title, ok := "", false
	for _, l := range lessons {
		if l.ID == due.LessonID {
			title, ok = l.Title, true
		}
	}
	if !ok {
		return nil, nil // урок не опубликован или удалён
	}
	members, err := s.repo.ListMemberIDs(ctx, due.GroupID)
	if err != nil || len(members) == 0 {
		return nil, err
	}

	targets := members
	if due.Kind == groupsdomain.ReminderDueSoon {
		tasks, err := s.content.ListTasks(ctx, g.CourseID())
		if err != nil {
			return nil, err
		}
		var taskIDs []int64
		for _, t := range tasks {
			if t.LessonID != nil && *t.LessonID == due.LessonID {
				taskIDs = append(taskIDs, t.ID)
			}
		}
		if len(taskIDs) == 0 {
			return nil, nil // у теории сдавать нечего
		}
		cells, err := s.submissions.ProgressCells(ctx, members, taskIDs)
		if err != nil {
			return nil, err
		}
		passed := make(map[int64]int, len(members))
		for _, c := range cells {
			if c.FirstPassedAt != nil {
				passed[c.UserID]++
			}
		}
		targets = make([]int64, 0, len(members))
		for _, id := range members {
			if passed[id] < len(taskIDs) {
				targets = append(targets, id)
			}
		}
	}
	if len(targets) == 0 {
		return nil, nil
	}
	return &ReminderAudience{GroupName: g.Name(), CourseID: g.CourseID(), LessonTitle: title, UserIDs: targets}, nil
}
