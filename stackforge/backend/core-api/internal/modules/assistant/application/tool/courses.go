package tool

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	assistantport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/assistant/application/port"
	assistantdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/assistant/domain"
)

const (
	defaultCourseLimit = 5
	maxCourseLimit     = 8
	// maxDescriptionCourse — сколько описания курса отдаётся модели.
	maxCourseDescriptionRunes = 600
)

func courseHref(id int64) string { return fmt.Sprintf("/courses/%d", id) }

// courseMeta — «Программирование · 12 уроков · пройдено 40%».
func courseMeta(c assistantport.CourseBrief) string {
	parts := []string{}
	if l := branchLabel[c.Branch]; l != "" {
		parts = append(parts, l)
	}
	if c.Lessons > 0 {
		parts = append(parts, fmt.Sprintf("%d %s", c.Lessons, pluralRu(c.Lessons, "урок", "урока", "уроков")))
	}
	if c.Enrolled {
		parts = append(parts, fmt.Sprintf("пройдено %d%%", c.Progress))
	}
	return strings.Join(parts, " · ")
}

// pluralRu — склонение по числу: 1 урок, 2 урока, 5 уроков.
func pluralRu(n int, one, few, many string) string {
	n10, n100 := n%10, n%100
	switch {
	case n10 == 1 && n100 != 11:
		return one
	case n10 >= 2 && n10 <= 4 && (n100 < 12 || n100 > 14):
		return few
	}
	return many
}

func courseCard(c assistantport.CourseBrief) assistantdomain.Card {
	return assistantdomain.Card{Kind: "course", ID: c.ID, Title: c.Title, Meta: courseMeta(c), Href: courseHref(c.ID)}
}

func courseLine(c assistantport.CourseBrief) string {
	state := "записан"
	if !c.Enrolled {
		state = "не записан"
	}
	return fmt.Sprintf("[id=%d] %s — %s; задач: %d; пользователь %s", c.ID, c.Title, courseMeta(c), c.Tasks, state)
}

// SearchCourses — поиск по каталогу курсов.
type SearchCourses struct {
	catalog assistantport.CourseCatalog
}

func NewSearchCourses(c assistantport.CourseCatalog) *SearchCourses {
	return &SearchCourses{catalog: c}
}

type searchCoursesArgs struct {
	Query  string `json:"query"`
	Branch string `json:"branch"`
	Limit  int    `json:"limit"`
}

func (*SearchCourses) Spec() assistantport.ToolSpec {
	return assistantport.ToolSpec{
		Name: "search_courses",
		Description: "Поиск курсов платформы. Возвращает курсы с id, веткой, числом уроков и прогрессом пользователя. " +
			"Используй, когда спрашивают, какие есть курсы, с чего начать, есть ли курс по теме. Без query вернёт весь каталог.",
		Parameters: json.RawMessage(`{"type":"object","properties":{
			"query":{"type":"string","description":"Тема или слово из названия курса по-русски, например «Python»; пусто — все курсы"},
			"branch":{"type":"string","enum":["programming","devops"],"description":"Ветка: programming — курсы с проверкой кода, devops — Linux-песочницы"},
			"limit":{"type":"integer","minimum":1,"maximum":8,"description":"Сколько показать (по умолчанию 5)"}
		}}`),
	}
}

func (*SearchCourses) Label(args json.RawMessage) string {
	var a searchCoursesArgs
	if decode(args, &a) != nil || strings.TrimSpace(a.Query) == "" {
		return "Смотрю каталог курсов"
	}
	return "Ищу курсы: " + truncate(a.Query, 50)
}

func (t *SearchCourses) Run(ctx context.Context, actor assistantport.Actor, args json.RawMessage) (Result, error) {
	var a searchCoursesArgs
	if err := decode(args, &a); err != nil {
		return Result{}, err
	}
	branch := ""
	if a.Branch != "" {
		b, ok := branchByArg[a.Branch]
		if !ok {
			return Result{}, argErrorf("branch: programming или devops")
		}
		branch = b
	}
	limit := a.Limit
	if limit <= 0 {
		limit = defaultCourseLimit
	}
	if limit > maxCourseLimit {
		limit = maxCourseLimit
	}
	items, total, err := t.catalog.SearchCourses(ctx, actor, strings.TrimSpace(a.Query), 200)
	if err != nil {
		return Result{}, err
	}
	// Ветка отбирается здесь, а не в запросе: курсов единицы и десятки.
	filtered := items[:0:0]
	for _, c := range items {
		if branch == "" || c.Branch == branch {
			filtered = append(filtered, c)
		}
	}
	total = len(filtered)
	if len(filtered) > limit {
		filtered = filtered[:limit]
	}
	if len(filtered) == 0 {
		return Result{Text: "Подходящих курсов не найдено.", Summary: "Ничего не найдено"}, nil
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Найдено курсов: %d, показаны первые %d.\n", total, len(filtered))
	cards := make([]assistantdomain.Card, len(filtered))
	for i, c := range filtered {
		fmt.Fprintf(&b, "%d. %s\n", i+1, courseLine(c))
		cards[i] = courseCard(c)
	}
	b.WriteString("\nОтветь пользователю: назови курсы по названиям и коротко скажи, с какого начать. Ссылки и id не пиши — карточки показываются сами.")
	summary := fmt.Sprintf("Найдено: %d", total)
	if total > len(filtered) {
		summary = fmt.Sprintf("Найдено: %d, показаны %d", total, len(filtered))
	}
	return Result{Text: b.String(), Summary: summary, Cards: cards}, nil
}

// GetCourse — курс с оглавлением.
type GetCourse struct {
	catalog assistantport.CourseCatalog
}

func NewGetCourse(c assistantport.CourseCatalog) *GetCourse { return &GetCourse{catalog: c} }

type getCourseArgs struct {
	ID int64 `json:"id"`
}

func (*GetCourse) Spec() assistantport.ToolSpec {
	return assistantport.ToolSpec{
		Name:        "get_course",
		Description: "Описание курса и его оглавление по id (id берётся из search_courses): уроки, сколько в них задач и сколько решил пользователь, с какого урока продолжать.",
		Parameters: json.RawMessage(`{"type":"object","properties":{
			"id":{"type":"integer","description":"id курса"}
		},"required":["id"]}`),
	}
}

func (*GetCourse) Label(args json.RawMessage) string {
	var a getCourseArgs
	if decode(args, &a) != nil || a.ID == 0 {
		return "Читаю оглавление курса"
	}
	return fmt.Sprintf("Читаю оглавление курса #%d", a.ID)
}

func (t *GetCourse) Run(ctx context.Context, actor assistantport.Actor, args json.RawMessage) (Result, error) {
	var a getCourseArgs
	if err := decode(args, &a); err != nil {
		return Result{}, err
	}
	if a.ID <= 0 {
		return Result{}, argErrorf("укажите id курса (число из результата search_courses)")
	}
	c, err := t.catalog.GetCourse(ctx, actor, a.ID)
	if err != nil {
		return Result{}, err
	}
	if c == nil {
		return Result{Text: "Курс не найден или недоступен пользователю.", Summary: "Курс не найден"}, nil
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s\n", courseLine(c.CourseBrief))
	if d := truncate(c.Description, maxCourseDescriptionRunes); d != "" {
		fmt.Fprintf(&b, "<описание_курса>\n%s\n</описание_курса>\n", d)
	}
	if len(c.Lessons) > 0 {
		b.WriteString("Оглавление:\n")
		for i, l := range c.Lessons {
			fmt.Fprintf(&b, "%d. %s — задач: %d, решено: %d\n", i+1, l.Title, l.Tasks, l.Passed)
		}
	}
	if c.NextLesson != nil {
		fmt.Fprintf(&b, "Продолжить с урока: «%s».\n", c.NextLesson.Title)
	}
	b.WriteString("\nОтветь пользователю кратко своими словами: о чём курс и с какого урока начать или продолжить.")
	return Result{Text: b.String(), Summary: "Курс получен", Cards: []assistantdomain.Card{courseCard(c.CourseBrief)}}, nil
}
