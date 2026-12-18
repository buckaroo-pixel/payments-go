package domain

import (
	"testing"
	"time"
)

func ptr[T any](v T) *T { return &v }

func journalFixture() ([]JournalLesson, []JournalTask, []Student, []CellInput, time.Time) {
	t0 := time.Date(2026, 9, 1, 10, 0, 0, 0, time.UTC)
	lessons := []JournalLesson{{ID: 1, Title: "Переменные"}, {ID: 2, Title: "Пустой урок"}, {ID: 3, Title: "Циклы"}}
	tasks := []JournalTask{
		{ID: 10, Title: "a", LessonID: ptr(int64(1)), Points: 2},
		{ID: 30, Title: "c", LessonID: ptr(int64(3)), Points: 5},
		{ID: 11, Title: "b", LessonID: ptr(int64(1)), Points: 3},
		{ID: 40, Title: "вне урока", Points: 1},
	}
	students := []Student{
		{UserID: 1, Nickname: "zed"},
		{UserID: 2, Nickname: "b", FirstName: "Ёлка", LastName: "Петрова"},
		{UserID: 3, Nickname: "a", FirstName: "Иван", LastName: "Егоров"},
	}
	cells := []CellInput{
		{UserID: 3, TaskID: 10, Attempts: 3, AttemptsToPass: 2, FirstAttemptAt: t0, FirstPassedAt: ptr(t0.Add(10 * time.Minute))},
		{UserID: 3, TaskID: 11, Attempts: 1, AttemptsToPass: 1, FirstAttemptAt: t0, FirstPassedAt: ptr(t0.Add(30 * time.Minute))},
		{UserID: 2, TaskID: 10, Attempts: 4, AttemptsToPass: 4, FirstAttemptAt: t0, FirstPassedAt: ptr(t0.Add(time.Hour))},
		{UserID: 2, TaskID: 11, Attempts: 5, FirstAttemptAt: t0},
		{UserID: 1, TaskID: 11, Attempts: 1, FirstAttemptAt: t0, InReview: true},
		{UserID: 1, TaskID: 30, Attempts: 2, FirstAttemptAt: t0},
		{UserID: 99, TaskID: 30, Attempts: 9, FirstAttemptAt: t0}, // не участник потока
	}
	return lessons, tasks, students, cells, t0
}

func TestBuildJournal(t *testing.T) {
	lessons, tasks, students, cells, _ := journalFixture()
	j := BuildJournal(lessons, tasks, students, cells, map[int64]int{3: 50}, nil, time.Time{})

	if len(j.Sections) != 3 || j.Sections[0].Title != "Переменные" || j.Sections[1].Title != "Циклы" || j.Sections[2].Title != NoLessonTitle {
		t.Fatalf("разделы: урок без задач пропущен, задачи без урока — последними; получено %+v", j.Sections)
	}
	if got := j.Sections[0].Tasks; len(got) != 2 || got[0].ID != 10 || got[1].ID != 11 {
		t.Errorf("задачи урока — в порядке курса, получено %+v", got)
	}
	if j.MaxPoints != 11 {
		t.Errorf("MaxPoints = %d, want 11", j.MaxPoints)
	}
	order := []int64{j.Rows[0].Student.UserID, j.Rows[1].Student.UserID, j.Rows[2].Student.UserID}
	if order[0] != 3 || order[1] != 2 || order[2] != 1 {
		t.Errorf("строки по фамилии, без имени — в конце: %v, want [3 2 1]", order)
	}
	egorov := j.Rows[0]
	if egorov.Solved != 2 || egorov.Points != 5 || egorov.ProgressPct != 50 {
		t.Errorf("Егоров: решено %d, очки %d, прогресс %d; want 2, 5, 50", egorov.Solved, egorov.Points, egorov.ProgressPct)
	}
	zed := j.Rows[2]
	want := []CellStatus{CellNone, CellReview, CellFailed, CellNone}
	for i, c := range zed.Cells {
		if c.Status != want[i] {
			t.Errorf("zed, столбец %d: %s, want %s", i, c.Status, want[i])
		}
	}
}

func TestBuildAnalytics(t *testing.T) {
	lessons, tasks, students, cells, _ := journalFixture()
	j := BuildJournal(lessons, tasks, students, cells, nil, nil, time.Time{})
	a := BuildAnalytics(j, cells, time.Time{})

	if a.Members != 3 || len(a.Tasks) != 4 {
		t.Fatalf("Members=%d Tasks=%d, want 3 и 4", a.Members, len(a.Tasks))
	}
	ta := a.Tasks[0] // задача 10: решили двое — за 2 и 4 попытки, за 10 мин и час
	if ta.Solved != 2 || ta.Attempted != 2 || ta.Stuck != 0 {
		t.Errorf("задача 10: %+v", ta)
	}
	if ta.MedianAttemptsToPass == nil || *ta.MedianAttemptsToPass != 3 {
		t.Errorf("медиана попыток = %v, want 3", ta.MedianAttemptsToPass)
	}
	if ta.MedianSolveTime == nil || *ta.MedianSolveTime != 35*time.Minute {
		t.Errorf("медиана времени = %v, want 35m", ta.MedianSolveTime)
	}
	tb := a.Tasks[1] // задача 11: Егоров решил, Петрова застряла, zed на проверке
	if tb.Solved != 1 || tb.Stuck != 1 || tb.InReview != 1 || tb.Attempted != 3 {
		t.Errorf("задача 11: %+v", tb)
	}
	tc := a.Tasks[2] // задача 30: застрял только zed — чужой пользователь 99 не в счёт
	if tc.Stuck != 1 || tc.Attempted != 1 || tc.MedianAttemptsToPass != nil {
		t.Errorf("задача 30: %+v", tc)
	}
	if len(a.Lessons) != 2 || a.Lessons[0].Completed != 1 || a.Lessons[1].Completed != 0 {
		t.Errorf("воронка уроков: %+v, want Переменные=1, Циклы=0", a.Lessons)
	}
	if len(a.Hardest) != 2 || a.Hardest[0] != 1 || a.Hardest[1] != 2 {
		t.Errorf("где застревают: %v, want [1 2] (у 11 медиана попыток выше)", a.Hardest)
	}
}
