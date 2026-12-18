package domain

import (
	"sort"
	"strings"
	"time"
)

// Журнал потока — таблица «студент × задача курса» и аналитика по ней.
// Всё здесь — чистые функции над уже прочитанными данными: правила статуса
// ячейки, порядок столбцов и строк, медианы и «где застревают» одни для
// экрана, выгрузки ведомости и аналитики.

// JournalLesson — урок курса в порядке оглавления.
type JournalLesson struct {
	ID    int64
	Title string
}

// JournalTask — задача курса: столбец журнала. LessonID — nil у задачи
// без урока (такие идут последним разделом).
type JournalTask struct {
	ID       int64
	Title    string
	LessonID *int64
	Points   int
}

// Student — участник потока: строка журнала.
type Student struct {
	UserID    int64
	Nickname  string
	FirstName string
	LastName  string
}

// FullName — «Фамилия Имя», как в ведомости; пусто, если имя не заполнено.
func (s Student) FullName() string {
	return strings.TrimSpace(s.LastName + " " + s.FirstName)
}

// CellInput — сдачи одного студента по одной задаче (только не пробные).
type CellInput struct {
	UserID         int64
	TaskID         int64
	Attempts       int
	AttemptsToPass int
	FirstAttemptAt time.Time
	FirstPassedAt  *time.Time
	InReview       bool
}

// CellStatus — состояние ячейки журнала.
type CellStatus string

const (
	CellPassed CellStatus = "passed" // есть зачтённая сдача
	CellReview CellStatus = "review" // зачёта нет, сдача ждёт ручной проверки
	CellFailed CellStatus = "failed" // сдачи есть, ни одна не зачтена
	CellNone   CellStatus = "none"   // не приступал
)

// Status — правило ячейки: зачёт важнее всего (повторные попытки после
// зачёта его не отменяют), затем ожидание проверки, затем неудачи.
func (c CellInput) Status() CellStatus {
	switch {
	case c.FirstPassedAt != nil:
		return CellPassed
	case c.InReview:
		return CellReview
	case c.Attempts > 0:
		return CellFailed
	default:
		return CellNone
	}
}

// JournalCell — ячейка журнала.
type JournalCell struct {
	Status   CellStatus
	Attempts int
	PassedAt *time.Time
	// Overdue — срок урока прошёл, а задача не сдана; Late — сдана после срока.
	Overdue bool
	Late    bool
}

// JournalSection — раздел столбцов: урок и его задачи в порядке курса.
// LessonID — nil у раздела «Без урока».
type JournalSection struct {
	LessonID *int64
	Title    string
	Tasks    []JournalTask
	// OpensAt/DueAt — расписание урока в потоке (nil — не задано).
	OpensAt *time.Time
	DueAt   *time.Time
}

// JournalRow — строка журнала; Cells выровнены по Journal.Tasks().
type JournalRow struct {
	Student     Student
	Cells       []JournalCell
	Solved      int
	Points      int
	ProgressPct int
}

// Journal — журнал потока целиком.
type Journal struct {
	Sections  []JournalSection
	Rows      []JournalRow
	MaxPoints int
}

// NoLessonTitle — раздел задач курса, не привязанных к уроку.
const NoLessonTitle = "Без урока"

// Tasks — столбцы журнала подряд, в порядке разделов.
func (j Journal) Tasks() []JournalTask {
	var tasks []JournalTask
	for _, s := range j.Sections {
		tasks = append(tasks, s.Tasks...)
	}
	return tasks
}

// BuildJournal собирает журнал: разделы — уроки в порядке оглавления
// (урок без задач не попадает), задачи внутри — в порядке курса, задачи без
// урока или с чужим уроком — последним разделом. Строки — по фамилии и
// имени, без имени — по нику, в конце. progress — прогресс записи на курс
// (единственный писатель — enrollment), не пересчитывается здесь.
// schedule — расписание потока по урокам (может быть пустым), now — момент, на
// который считается просрочка.
func BuildJournal(lessons []JournalLesson, tasks []JournalTask, students []Student, cells []CellInput, progress map[int64]int, schedule map[int64]ScheduleEntry, now time.Time) Journal {
	byLesson := make(map[int64][]JournalTask, len(lessons))
	known := make(map[int64]bool, len(lessons))
	for _, l := range lessons {
		known[l.ID] = true
	}
	var loose []JournalTask
	j := Journal{Sections: make([]JournalSection, 0, len(lessons)+1)}
	for _, t := range tasks {
		j.MaxPoints += t.Points
		if t.LessonID != nil && known[*t.LessonID] {
			byLesson[*t.LessonID] = append(byLesson[*t.LessonID], t)
		} else {
			loose = append(loose, t)
		}
	}
	for _, l := range lessons {
		if ts := byLesson[l.ID]; len(ts) > 0 {
			id := l.ID
			sec := JournalSection{LessonID: &id, Title: l.Title, Tasks: ts}
			if e, ok := schedule[l.ID]; ok {
				sec.OpensAt, sec.DueAt = e.OpensAt, e.DueAt
			}
			j.Sections = append(j.Sections, sec)
		}
	}
	if len(loose) > 0 {
		j.Sections = append(j.Sections, JournalSection{Title: NoLessonTitle, Tasks: loose})
	}

	type key struct{ user, task int64 }
	byPair := make(map[key]CellInput, len(cells))
	for _, c := range cells {
		byPair[key{c.UserID, c.TaskID}] = c
	}

	columns := j.Tasks()
	// Срок каждого столбца — срок его урока.
	dueOf := make([]*time.Time, 0, len(columns))
	for _, sec := range j.Sections {
		for range sec.Tasks {
			dueOf = append(dueOf, sec.DueAt)
		}
	}
	j.Rows = make([]JournalRow, len(students))
	for i, s := range students {
		row := JournalRow{Student: s, Cells: make([]JournalCell, len(columns)), ProgressPct: progress[s.UserID]}
		for k, t := range columns {
			c := byPair[key{s.UserID, t.ID}]
			row.Cells[k] = JournalCell{Status: c.Status(), Attempts: c.Attempts, PassedAt: c.FirstPassedAt}
			row.Cells[k].Overdue = IsOverdueCell(row.Cells[k].Status, dueOf[k], now)
			row.Cells[k].Late = IsLateCell(c.FirstPassedAt, dueOf[k])
			if row.Cells[k].Status == CellPassed {
				row.Solved++
				row.Points += t.Points
			}
		}
		j.Rows[i] = row
	}
	sort.SliceStable(j.Rows, func(a, b int) bool { return studentLess(j.Rows[a].Student, j.Rows[b].Student) })
	return j
}

// studentLess — порядок ведомости: у кого есть имя — по «Фамилия Имя» без
// учёта регистра (ё приравнена к е), остальные — после, по нику.
func studentLess(a, b Student) bool {
	an, bn := sortKey(a.FullName()), sortKey(b.FullName())
	if (an == "") != (bn == "") {
		return an != ""
	}
	if an != bn {
		return an < bn
	}
	return sortKey(a.Nickname) < sortKey(b.Nickname)
}

func sortKey(s string) string {
	return strings.ReplaceAll(strings.ToLower(s), "ё", "е")
}

// TaskAnalytics — задача глазами потока. MedianAttemptsToPass и
// MedianSolveTime — по тем, кто решил (nil — никто); SolveTime — от первой
// сдачи до первого зачёта.
type TaskAnalytics struct {
	Task                 JournalTask
	LessonTitle          string
	Solved               int
	Attempted            int
	InReview             int
	Stuck                int
	MedianAttemptsToPass *float64
	MedianSolveTime      *time.Duration
}

// LessonFunnel — сколько участников закрыли урок (зачёт по всем его задачам).
type LessonFunnel struct {
	LessonID  int64
	Title     string
	Completed int
	// DueAt — срок урока в потоке; Overdue — сколько участников не закрыли урок к
	// сроку (только если срок прошёл).
	DueAt   *time.Time
	Overdue int
}

// Analytics — аналитика потока по курсу.
type Analytics struct {
	Members int
	Tasks   []TaskAnalytics
	Lessons []LessonFunnel
	// Hardest — индексы в Tasks: где застревают (начали, но не решили),
	// больше застрявших — выше, при равенстве — больше медиана попыток;
	// не больше HardestLimit, задачи без застрявших не попадают.
	Hardest []int
}

// HardestLimit — сколько задач показывает блок «Где застревают».
const HardestLimit = 5

// BuildAnalytics считает аналитику по журналу и тем же сырым ячейкам
// (медианам нужны попытки до зачёта и первая сдача, которых в журнале нет).
// «Застрял» — начал, но зачёта нет и сдача не ждёт проверки: ожидание
// проверки — не застревание студента. Учитываются только участники журнала.
func BuildAnalytics(j Journal, cells []CellInput, now time.Time) Analytics {
	a := Analytics{Members: len(j.Rows)}
	member := make(map[int64]bool, len(j.Rows))
	for _, row := range j.Rows {
		member[row.Student.UserID] = true
	}
	attempts := make(map[int64][]float64)
	times := make(map[int64][]time.Duration)
	for _, c := range cells {
		if !member[c.UserID] || c.FirstPassedAt == nil {
			continue
		}
		attempts[c.TaskID] = append(attempts[c.TaskID], float64(c.AttemptsToPass))
		times[c.TaskID] = append(times[c.TaskID], c.FirstPassedAt.Sub(c.FirstAttemptAt))
	}

	col := 0
	for _, s := range j.Sections {
		first := col
		for _, t := range s.Tasks {
			ta := TaskAnalytics{
				Task: t, LessonTitle: s.Title,
				MedianAttemptsToPass: medianFloat(attempts[t.ID]),
				MedianSolveTime:      medianDuration(times[t.ID]),
			}
			for _, row := range j.Rows {
				c := row.Cells[col]
				if c.Attempts > 0 {
					ta.Attempted++
				}
				switch c.Status {
				case CellPassed:
					ta.Solved++
				case CellReview:
					ta.InReview++
				case CellFailed:
					ta.Stuck++
				}
			}
			a.Tasks = append(a.Tasks, ta)
			col++
		}
		if s.LessonID == nil {
			continue
		}
		lf := LessonFunnel{LessonID: *s.LessonID, Title: s.Title, DueAt: s.DueAt}
		for _, row := range j.Rows {
			closed := true
			for _, c := range row.Cells[first:col] {
				if c.Status != CellPassed {
					closed = false
					break
				}
			}
			if closed {
				lf.Completed++
			} else if s.DueAt != nil && now.After(*s.DueAt) {
				lf.Overdue++
			}
		}
		a.Lessons = append(a.Lessons, lf)
	}
	a.Hardest = hardest(a.Tasks)
	return a
}

func hardest(tasks []TaskAnalytics) []int {
	idx := make([]int, 0, len(tasks))
	for i, t := range tasks {
		if t.Stuck > 0 {
			idx = append(idx, i)
		}
	}
	sort.SliceStable(idx, func(x, y int) bool {
		a, b := tasks[idx[x]], tasks[idx[y]]
		if a.Stuck != b.Stuck {
			return a.Stuck > b.Stuck
		}
		return valueOr(a.MedianAttemptsToPass) > valueOr(b.MedianAttemptsToPass)
	})
	if len(idx) > HardestLimit {
		idx = idx[:HardestLimit]
	}
	return idx
}

func valueOr(p *float64) float64 {
	if p == nil {
		return 0
	}
	return *p
}

func medianFloat(xs []float64) *float64 {
	if len(xs) == 0 {
		return nil
	}
	s := append([]float64(nil), xs...)
	sort.Float64s(s)
	m := s[len(s)/2]
	if len(s)%2 == 0 {
		m = (s[len(s)/2-1] + s[len(s)/2]) / 2
	}
	return &m
}

func medianDuration(ds []time.Duration) *time.Duration {
	if len(ds) == 0 {
		return nil
	}
	s := append([]time.Duration(nil), ds...)
	sort.Slice(s, func(i, j int) bool { return s[i] < s[j] })
	m := s[len(s)/2]
	if len(s)%2 == 0 {
		m = (s[len(s)/2-1] + s[len(s)/2]) / 2
	}
	return &m
}
