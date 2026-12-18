package domain

import (
	"testing"
	"time"
)

func at(h int) *time.Time {
	t := time.Date(2026, 10, 10, 0, 0, 0, 0, time.UTC).Add(time.Duration(h) * time.Hour)
	return &t
}

// Состояние урока по расписанию: сдан важнее срока; прошедший срок без сдачи —
// просрочен; до открытия — «ещё не открыт»; за двое суток до срока — «срок скоро»;
// у урока-теории (без задач) просрочки и «срока скоро» нет.
func TestEvaluateSchedule(t *testing.T) {
	now := *at(100)
	cases := []struct {
		name     string
		e        ScheduleEntry
		hasTasks bool
		done     bool
		want     ScheduleState
	}{
		{"нет расписания", ScheduleEntry{}, true, false, ScheduleNone},
		{"сдан до срока", ScheduleEntry{DueAt: at(10)}, true, true, ScheduleDone},
		{"сдан после срока — всё равно сдан", ScheduleEntry{DueAt: at(10)}, true, true, ScheduleDone},
		{"срок прошёл, не сдан", ScheduleEntry{DueAt: at(10)}, true, false, ScheduleOverdue},
		{"ещё не открыт", ScheduleEntry{OpensAt: at(200)}, true, false, ScheduleUpcoming},
		{"не открыт, срок далеко", ScheduleEntry{OpensAt: at(200), DueAt: at(400)}, true, false, ScheduleUpcoming},
		{"срок через сутки", ScheduleEntry{OpensAt: at(1), DueAt: at(124)}, true, false, ScheduleDueSoon},
		{"срок ровно через 48 часов", ScheduleEntry{DueAt: at(148)}, true, false, ScheduleDueSoon},
		{"срок через 49 часов", ScheduleEntry{DueAt: at(149)}, true, false, ScheduleOpen},
		{"только дата открытия, открыт", ScheduleEntry{OpensAt: at(1)}, true, false, ScheduleOpen},
		{"теория после срока — не просрочена", ScheduleEntry{DueAt: at(10)}, false, false, ScheduleOpen},
		{"теория до открытия", ScheduleEntry{OpensAt: at(200)}, false, false, ScheduleUpcoming},
	}
	for _, c := range cases {
		if got := EvaluateSchedule(c.e, now, c.hasTasks, c.done); got != c.want {
			t.Errorf("%s: %q, ожидали %q", c.name, got, c.want)
		}
	}
}

func TestScheduleEntryValidate(t *testing.T) {
	if (ScheduleEntry{LessonID: 1}).Validate() == nil {
		t.Error("запись без дат должна отклоняться")
	}
	if (ScheduleEntry{LessonID: 1, OpensAt: at(10), DueAt: at(5)}).Validate() == nil {
		t.Error("открытие позже срока должно отклоняться")
	}
	if err := (ScheduleEntry{LessonID: 1, OpensAt: at(5), DueAt: at(5)}).Validate(); err != nil {
		t.Errorf("открытие в момент срока допустимо: %v", err)
	}
}

// Журнал со сроками: ячейка не сданной задачи после срока урока просрочена, сданная
// после срока — «с опозданием», сданная вовремя — обычная; без срока ничего не
// помечается. Аналитика считает, сколько участников не закрыли урок к сроку.
func TestJournalWithSchedule(t *testing.T) {
	lessons, tasks, students, cells, _ := journalFixture()
	// Срок первого урока давно прошёл.
	due := time.Date(2026, 9, 2, 0, 0, 0, 0, time.UTC)
	now := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	schedule := map[int64]ScheduleEntry{lessons[0].ID: {LessonID: lessons[0].ID, DueAt: &due}}
	j := BuildJournal(lessons, tasks, students, cells, nil, schedule, now)

	if j.Sections[0].DueAt == nil || !j.Sections[0].DueAt.Equal(due) {
		t.Fatalf("срок раздела не попал в журнал: %+v", j.Sections[0])
	}
	overdue, late := 0, 0
	for _, row := range j.Rows {
		for k, c := range row.Cells {
			if k >= len(j.Sections[0].Tasks) {
				continue
			}
			if c.Overdue {
				overdue++
				if c.Status == CellPassed {
					t.Fatal("сданная задача не может быть просроченной")
				}
			}
			if c.Late {
				late++
			}
		}
	}
	if overdue == 0 {
		t.Fatal("несданные задачи после срока должны быть просрочены")
	}
	// Тот же журнал без расписания — ни просрочки, ни опозданий.
	plain := BuildJournal(lessons, tasks, students, cells, nil, nil, now)
	for _, row := range plain.Rows {
		for _, c := range row.Cells {
			if c.Overdue || c.Late {
				t.Fatal("без расписания ячейки не помечаются")
			}
		}
	}
	a := BuildAnalytics(j, cells, now)
	var overdueLesson int
	for _, l := range a.Lessons {
		overdueLesson += l.Overdue
		if l.LessonID == lessons[0].ID && (l.DueAt == nil || !l.DueAt.Equal(due)) {
			t.Fatalf("срок урока не попал в воронку: %+v", l)
		}
	}
	if overdueLesson == 0 {
		t.Fatal("воронка должна считать просрочивших урок")
	}
	_ = late
}

// Планирование напоминаний: «открылся» — в момент открытия (давно прошедшее не
// объявляется, недавно прошедшее — сразу); «срок скоро» — за сутки до срока, но не раньше
// открытия, а при сроке ближе суток — сразу; прошедший срок напоминаний не даёт.
func TestPlanReminders(t *testing.T) {
	now := *at(100)
	hours := func(h int) time.Time { return *at(100 + h) }
	find := func(plans []PlannedReminder, kind ReminderKind) *PlannedReminder {
		for i := range plans {
			if plans[i].Due.Kind == kind {
				return &plans[i]
			}
		}
		return nil
	}

	// Открытие и срок в будущем: оба напоминания ставятся на свои моменты.
	p := PlanReminders(7, ScheduleEntry{LessonID: 1, OpensAt: at(110), DueAt: at(200)}, now)
	if o, d := find(p, ReminderOpened), find(p, ReminderDueSoon); o == nil || d == nil || !o.FireAt.Equal(hours(10)) || !d.FireAt.Equal(hours(100-24)) || o.Due.GroupID != 7 || !d.Due.At.Equal(hours(100)) {
		t.Fatalf("будущие даты: %+v", p)
	}
	// Срок ближе суток — «срок скоро» сразу; срок наступит — At остаётся сроком.
	p = PlanReminders(7, ScheduleEntry{LessonID: 1, DueAt: at(110)}, now)
	if d := find(p, ReminderDueSoon); len(p) != 1 || d == nil || !d.FireAt.Equal(now) || !d.Due.At.Equal(hours(10)) {
		t.Fatalf("срок через 10 часов: %+v", p)
	}
	// Срок скоро не раньше открытия урока.
	p = PlanReminders(7, ScheduleEntry{LessonID: 1, OpensAt: at(180), DueAt: at(190)}, now)
	if d := find(p, ReminderDueSoon); d == nil || !d.FireAt.Equal(hours(80)) {
		t.Fatalf("срок скоро до открытия: %+v", p)
	}
	// Открылся недавно — сразу; давно — не объявляется.
	if p = PlanReminders(7, ScheduleEntry{LessonID: 1, OpensAt: at(90)}, now); len(p) != 1 || !p[0].FireAt.Equal(now) {
		t.Fatalf("открылся 10 часов назад: %+v", p)
	}
	if p = PlanReminders(7, ScheduleEntry{LessonID: 1, OpensAt: at(10)}, now); len(p) != 0 {
		t.Fatalf("давно открытый урок не объявляется: %+v", p)
	}
	// Срок прошёл — напоминаний нет.
	if p = PlanReminders(7, ScheduleEntry{LessonID: 1, DueAt: at(50)}, now); len(p) != 0 {
		t.Fatalf("прошедший срок: %+v", p)
	}
}
