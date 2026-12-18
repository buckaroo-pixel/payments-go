package http

import (
	"encoding/csv"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"
	_ "time/tzdata" // часовой пояс ведомости (?tz=) — без системной базы зон в образе

	groupsquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/groups/application/query"
	groupsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/groups/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/httpx"
)

type journalGroupDTO struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	Institution string `json:"institution"`
	Term        string `json:"term"`
	CourseID    int64  `json:"course_id"`
}

type journalTaskDTO struct {
	ID     int64  `json:"id"`
	Title  string `json:"title"`
	Points int    `json:"points"`
}

type journalSectionDTO struct {
	LessonID *int64           `json:"lesson_id,omitempty"`
	Title    string           `json:"title"`
	Tasks    []journalTaskDTO `json:"tasks"`
	// OpensAt/DueAt — расписание урока в потоке (нет — не задано).
	OpensAt *time.Time `json:"opens_at,omitempty"`
	DueAt   *time.Time `json:"due_at,omitempty"`
}

type journalCellDTO struct {
	Status   groupsdomain.CellStatus `json:"status"`
	Attempts int                     `json:"attempts"`
	PassedAt *time.Time              `json:"passed_at,omitempty"`
	// Overdue — срок урока прошёл, а задача не сдана; Late — сдана после срока.
	Overdue bool `json:"overdue,omitempty"`
	Late    bool `json:"late,omitempty"`
}

type journalRowDTO struct {
	UserID   int64            `json:"user_id"`
	Nickname string           `json:"nickname"`
	FullName string           `json:"full_name"`
	Progress int              `json:"progress"`
	Solved   int              `json:"solved"`
	Points   int              `json:"points"`
	Cells    []journalCellDTO `json:"cells"`
}

// journalDTO — журнал потока: разделы-уроки со столбцами-задачами и строки
// участников; cells строки выровнены по задачам разделов подряд.
type journalDTO struct {
	Group       journalGroupDTO     `json:"group"`
	CourseTitle string              `json:"course_title"`
	Sections    []journalSectionDTO `json:"sections"`
	Rows        []journalRowDTO     `json:"rows"`
	TaskCount   int                 `json:"task_count"`
	MaxPoints   int                 `json:"max_points"`
}

func newJournalGroupDTO(v *groupsquery.JournalView) journalGroupDTO {
	g := v.Group
	return journalGroupDTO{ID: g.ID(), Name: g.Name(), Institution: g.Institution(), Term: g.Term(), CourseID: g.CourseID()}
}

func newJournalDTO(v *groupsquery.JournalView) journalDTO {
	j := v.Journal
	dto := journalDTO{
		Group: newJournalGroupDTO(v), CourseTitle: v.CourseTitle,
		Sections: make([]journalSectionDTO, len(j.Sections)), Rows: make([]journalRowDTO, len(j.Rows)),
		TaskCount: len(j.Tasks()), MaxPoints: j.MaxPoints,
	}
	for i, s := range j.Sections {
		tasks := make([]journalTaskDTO, len(s.Tasks))
		for k, t := range s.Tasks {
			tasks[k] = journalTaskDTO{ID: t.ID, Title: t.Title, Points: t.Points}
		}
		dto.Sections[i] = journalSectionDTO{LessonID: s.LessonID, Title: s.Title, Tasks: tasks, OpensAt: s.OpensAt, DueAt: s.DueAt}
	}
	for i, r := range j.Rows {
		cells := make([]journalCellDTO, len(r.Cells))
		for k, c := range r.Cells {
			cells[k] = journalCellDTO{Status: c.Status, Attempts: c.Attempts, PassedAt: c.PassedAt, Overdue: c.Overdue, Late: c.Late}
		}
		dto.Rows[i] = journalRowDTO{
			UserID: r.Student.UserID, Nickname: r.Student.Nickname, FullName: r.Student.FullName(),
			Progress: r.ProgressPct, Solved: r.Solved, Points: r.Points, Cells: cells,
		}
	}
	return dto
}

func handleJournal(qry *groupsquery.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		v, ok := loadJournal(w, r, qry)
		if !ok {
			return
		}
		httpx.WriteJSON(w, http.StatusOK, newJournalDTO(v))
	}
}

func loadJournal(w http.ResponseWriter, r *http.Request, qry *groupsquery.Service) (*groupsquery.JournalView, bool) {
	id, err := httpx.ParseIDParam(r)
	if err != nil {
		httpx.WriteError(w, err)
		return nil, false
	}
	actorID, isAdmin, err := actor(r)
	if err != nil {
		httpx.WriteError(w, err)
		return nil, false
	}
	v, err := qry.Journal(r.Context(), actorID, isAdmin, id)
	if err != nil {
		httpx.WriteError(w, err)
		return nil, false
	}
	return v, true
}

// handleJournalCSV — ведомость потока для деканата: CSV в UTF-8 с BOM и
// разделителем «;» — так его без мастера импорта открывает Excel в русской
// локали. Даты зачёта — в поясе ?tz= (IANA, браузер преподавателя), без
// него — UTC.
func handleJournalCSV(qry *groupsquery.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		loc := time.UTC
		if tz := r.URL.Query().Get("tz"); tz != "" {
			l, err := time.LoadLocation(tz)
			if err != nil {
				httpx.WriteError(w, apperr.Invalid("неизвестный часовой пояс"))
				return
			}
			loc = l
		}
		v, ok := loadJournal(w, r, qry)
		if !ok {
			return
		}

		now := time.Now().In(loc)
		filename := fmt.Sprintf("ведомость %s %s.csv", v.Group.Name(), now.Format("2006-01-02"))
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", "attachment; filename=\"vedomost.csv\"; filename*=UTF-8''"+url.PathEscape(filename))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("\uFEFF"))
		_ = writeJournalCSV(w, v, now, loc)
	}
}

func writeJournalCSV(w interface{ Write([]byte) (int, error) }, v *groupsquery.JournalView, now time.Time, loc *time.Location) error {
	cw := csv.NewWriter(w)
	cw.Comma = ';'
	j := v.Journal
	g := v.Group
	tasks := j.Tasks()

	_ = cw.Write([]string{"Ведомость", g.Institution() + " · " + g.Name() + " · " + g.Term(), "Курс: " + v.CourseTitle, "Выгружено: " + now.Format("02.01.2006 15:04")})
	_ = cw.Write(nil)

	header := []string{"№", "Студент", "Ник"}
	for _, s := range j.Sections {
		for _, t := range s.Tasks {
			header = append(header, fmt.Sprintf("%s / %s (%d очк.)", s.Title, t.Title, t.Points))
		}
	}
	header = append(header,
		fmt.Sprintf("Решено (из %d)", len(tasks)),
		fmt.Sprintf("Очки (из %d)", j.MaxPoints),
		"Прогресс, %",
	)
	_ = cw.Write(header)

	for i, row := range j.Rows {
		rec := []string{strconv.Itoa(i + 1), row.Student.FullName(), row.Student.Nickname}
		for _, c := range row.Cells {
			rec = append(rec, cellText(c, loc))
		}
		rec = append(rec, strconv.Itoa(row.Solved), strconv.Itoa(row.Points), strconv.Itoa(row.ProgressPct))
		_ = cw.Write(rec)
	}
	cw.Flush()
	return cw.Error()
}

// cellText — ячейка ведомости словами: «зачтено 12.09.2026», «на проверке»,
// «не зачтено (3 попытки)»; не приступал — пусто.
func cellText(c groupsdomain.JournalCell, loc *time.Location) string {
	switch c.Status {
	case groupsdomain.CellPassed:
		return "зачтено " + c.PassedAt.In(loc).Format("02.01.2006")
	case groupsdomain.CellReview:
		return "на проверке"
	case groupsdomain.CellFailed:
		return fmt.Sprintf("не зачтено (%d %s)", c.Attempts, attemptsWord(c.Attempts))
	default:
		return ""
	}
}

func attemptsWord(n int) string {
	mod10, mod100 := n%10, n%100
	switch {
	case mod10 == 1 && mod100 != 11:
		return "попытка"
	case mod10 >= 2 && mod10 <= 4 && (mod100 < 10 || mod100 >= 20):
		return "попытки"
	default:
		return "попыток"
	}
}

type analyticsTaskDTO struct {
	TaskID             int64    `json:"task_id"`
	Title              string   `json:"title"`
	LessonTitle        string   `json:"lesson_title"`
	Points             int      `json:"points"`
	Solved             int      `json:"solved"`
	SolvedPct          int      `json:"solved_pct"`
	Attempted          int      `json:"attempted"`
	InReview           int      `json:"in_review"`
	Stuck              int      `json:"stuck"`
	MedianAttempts     *float64 `json:"median_attempts,omitempty"`
	MedianSolveSeconds *int64   `json:"median_solve_seconds,omitempty"`
}

type analyticsLessonDTO struct {
	LessonID     int64  `json:"lesson_id"`
	Title        string `json:"title"`
	Completed    int    `json:"completed"`
	CompletedPct int    `json:"completed_pct"`
	// DueAt — срок урока в потоке; Overdue — сколько участников не закрыли урок к
	// сроку (только когда срок прошёл).
	DueAt   *time.Time `json:"due_at,omitempty"`
	Overdue int        `json:"overdue,omitempty"`
}

// analyticsDTO — аналитика потока: задачи в порядке курса, воронка уроков
// и «где застревают» (id задач, самые проблемные первыми). Проценты — от
// числа участников потока.
type analyticsDTO struct {
	Group       journalGroupDTO      `json:"group"`
	CourseTitle string               `json:"course_title"`
	Members     int                  `json:"members"`
	Tasks       []analyticsTaskDTO   `json:"tasks"`
	Lessons     []analyticsLessonDTO `json:"lessons"`
	Hardest     []int64              `json:"hardest"`
}

func pct(n, total int) int {
	if total == 0 {
		return 0
	}
	return n * 100 / total
}

func handleAnalytics(qry *groupsquery.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := httpx.ParseIDParam(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		actorID, isAdmin, err := actor(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		v, a, err := qry.Analytics(r.Context(), actorID, isAdmin, id)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		dto := analyticsDTO{
			Group: newJournalGroupDTO(v), CourseTitle: v.CourseTitle, Members: a.Members,
			Tasks:   make([]analyticsTaskDTO, len(a.Tasks)),
			Lessons: make([]analyticsLessonDTO, len(a.Lessons)),
			Hardest: make([]int64, len(a.Hardest)),
		}
		for i, t := range a.Tasks {
			td := analyticsTaskDTO{
				TaskID: t.Task.ID, Title: t.Task.Title, LessonTitle: t.LessonTitle, Points: t.Task.Points,
				Solved: t.Solved, SolvedPct: pct(t.Solved, a.Members), Attempted: t.Attempted,
				InReview: t.InReview, Stuck: t.Stuck, MedianAttempts: t.MedianAttemptsToPass,
			}
			if t.MedianSolveTime != nil {
				sec := int64(t.MedianSolveTime.Seconds())
				td.MedianSolveSeconds = &sec
			}
			dto.Tasks[i] = td
		}
		for i, l := range a.Lessons {
			dto.Lessons[i] = analyticsLessonDTO{LessonID: l.LessonID, Title: l.Title, Completed: l.Completed, CompletedPct: pct(l.Completed, a.Members), DueAt: l.DueAt, Overdue: l.Overdue}
		}
		for i, idx := range a.Hardest {
			dto.Hardest[i] = a.Tasks[idx].Task.ID
		}
		httpx.WriteJSON(w, http.StatusOK, dto)
	}
}
