package tool

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	assistantport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/assistant/application/port"
)

type fakeCatalog struct {
	lastQuery assistantport.TaskQuery
	items     []assistantport.TaskBrief
	total     int
	detail    *assistantport.TaskDetail
}

func (f *fakeCatalog) SearchTasks(_ context.Context, _ assistantport.Actor, q assistantport.TaskQuery) ([]assistantport.TaskBrief, int, error) {
	f.lastQuery = q
	return f.items, f.total, nil
}

func (f *fakeCatalog) GetTask(context.Context, assistantport.Actor, int64) (*assistantport.TaskDetail, error) {
	return f.detail, nil
}

var rec = assistantport.TaskBrief{
	ID: 12, Title: "Разворот строки", Branch: "code_judge", Difficulty: "easy", Tier: "8 кю", Tags: []string{"строки", "рекурсия"}, Points: 10, State: "new",
}

// Параметры вызова превращаются в запрос каталога, результат — в текст для
// модели и карточки для интерфейса; лимит ограничен сверху.
func TestSearchTasksRun(t *testing.T) {
	cat := &fakeCatalog{items: []assistantport.TaskBrief{rec}, total: 14}
	res, err := NewSearchTasks(cat).Run(context.Background(), assistantport.Actor{UserID: 1},
		json.RawMessage(`{"query":" рекурсия ","branch":"programming","difficulty":["easy"],"level":"mine","unsolved_only":true,"sort":"easy","limit":50}`))
	if err != nil {
		t.Fatal(err)
	}
	q := cat.lastQuery
	if q.Text != "рекурсия" || q.Branch != "code_judge" || q.Level != "mine" || !q.OnlyUnsolved || q.Sort != "easy" || q.Limit != maxTaskLimit {
		t.Fatalf("запрос каталога: %+v", q)
	}
	if !strings.Contains(res.Text, "Найдено задач: 14") || !strings.Contains(res.Text, "[id=12] Разворот строки") || !strings.Contains(res.Text, "теги: строки, рекурсия") {
		t.Fatalf("текст для модели: %q", res.Text)
	}
	if res.Summary != "Найдено: 14, показаны 1" {
		t.Fatalf("сводка: %q", res.Summary)
	}
	if len(res.Cards) != 1 || res.Cards[0].Href != "/missions/12" || res.Cards[0].Meta != "8 кю · простая · Программирование" {
		t.Fatalf("карточки: %+v", res.Cards)
	}
}

// Задача курса ведёт в курс; пусто — понятный текст без карточек.
func TestSearchTasksCourseTaskAndEmpty(t *testing.T) {
	courseID := int64(3)
	inCourse := rec
	inCourse.CourseID = &courseID
	res, _ := NewSearchTasks(&fakeCatalog{items: []assistantport.TaskBrief{inCourse}, total: 1}).Run(context.Background(), assistantport.Actor{}, nil)
	if res.Cards[0].Href != "/courses/3/tasks/12" {
		t.Fatalf("ссылка задачи курса: %q", res.Cards[0].Href)
	}
	empty, err := NewSearchTasks(&fakeCatalog{}).Run(context.Background(), assistantport.Actor{}, json.RawMessage(`{}`))
	if err != nil || len(empty.Cards) != 0 || empty.Summary != "Ничего не найдено" {
		t.Fatalf("пустой результат: %+v err=%v", empty, err)
	}
}

// Ошибки модели в аргументах — ArgError (безопасно вернуть модели).
func TestSearchTasksArgErrors(t *testing.T) {
	st := NewSearchTasks(&fakeCatalog{})
	for name, args := range map[string]string{
		"не JSON":           `{"query":`,
		"ветка":             `{"branch":"cobol"}`,
		"сложность":         `{"difficulty":["impossible"]}`,
		"level":             `{"level":"hard"}`,
		"level и tier":      `{"level":"mine","tier":"k5"}`,
		"порядок":           `{"sort":"random"}`,
		"неверный тир":      `{"tier":"x9"}`,
		"тир вне диапазона": `{"tier":"k11"}`,
	} {
		_, err := st.Run(context.Background(), assistantport.Actor{}, json.RawMessage(args))
		var argErr *ArgError
		if !errors.As(err, &argErr) {
			t.Errorf("%s: ожидали ArgError, получили %v", name, err)
		}
	}
}

func TestGetTask(t *testing.T) {
	long := strings.Repeat("я", 5000)
	cat := &fakeCatalog{detail: &assistantport.TaskDetail{TaskBrief: rec, Description: long}}
	res, err := NewGetTask(cat).Run(context.Background(), assistantport.Actor{}, json.RawMessage(`{"id":12}`))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(res.Text, "<условие_задачи>") || len([]rune(res.Text)) > maxDescriptionRunes+400 {
		t.Fatalf("условие не обёрнуто или не обрезано: %d символов", len([]rune(res.Text)))
	}
	if len(res.Cards) != 1 || res.Cards[0].ID != 12 {
		t.Fatalf("карточка: %+v", res.Cards)
	}

	missing, err := NewGetTask(&fakeCatalog{}).Run(context.Background(), assistantport.Actor{}, json.RawMessage(`{"id":99}`))
	if err != nil || missing.Summary != "Задача не найдена" || len(missing.Cards) != 0 {
		t.Fatalf("несуществующая: %+v err=%v", missing, err)
	}
	var argErr *ArgError
	if _, err := NewGetTask(cat).Run(context.Background(), assistantport.Actor{}, json.RawMessage(`{}`)); !errors.As(err, &argErr) {
		t.Fatalf("без id: %v", err)
	}
}

type fakeKnowledge struct {
	chunks []assistantport.KnowledgeChunk
}

func (f fakeKnowledge) SearchChunks(context.Context, string, int) ([]assistantport.KnowledgeChunk, error) {
	return f.chunks, nil
}

func TestSearchKnowledge(t *testing.T) {
	k := NewSearchKnowledge(fakeKnowledge{chunks: []assistantport.KnowledgeChunk{{Title: "Дуэли", Content: "правила"}}})
	res, err := k.Run(context.Background(), assistantport.Actor{}, json.RawMessage(`{"query":"дуэли"}`))
	if err != nil || !strings.Contains(res.Text, "### Дуэли") || res.Summary != "Найдено фрагментов справки: 1" {
		t.Fatalf("res=%+v err=%v", res, err)
	}
	var argErr *ArgError
	if _, err := k.Run(context.Background(), assistantport.Actor{}, json.RawMessage(`{"query":"  "}`)); !errors.As(err, &argErr) {
		t.Fatalf("пустой запрос: %v", err)
	}
	if label := k.Label(json.RawMessage(`{"query":"как считаются очки"}`)); label != "Ищу в справке: как считаются очки" {
		t.Fatalf("подпись: %q", label)
	}
}

// Подпись шага собирается из фильтров, даже если аргументы кривые.
func TestLabels(t *testing.T) {
	st := NewSearchTasks(nil)
	if got := st.Label(json.RawMessage(`{"query":"рекурсия","difficulty":["easy"],"level":"mine"}`)); got != "Ищу задачи: «рекурсия», простая, по моему уровню" {
		t.Fatalf("подпись: %q", got)
	}
	if got := st.Label(json.RawMessage(`{`)); got != "Ищу задачи" {
		t.Fatalf("подпись при битых аргументах: %q", got)
	}
}

// Небольшие модели путают форму аргументов — читаем терпимо: сложность и теги
// и строкой, и списком, русские названия сложности, tag вместо tags, my_level,
// тир, положенный в level.
func TestSearchTasksLenientArgs(t *testing.T) {
	cases := map[string]struct {
		args  string
		check func(assistantport.TaskQuery) bool
	}{
		"сложность строкой": {`{"difficulty":"easy"}`, func(q assistantport.TaskQuery) bool { return len(q.Difficulties) == 1 && q.Difficulties[0] == "easy" }},
		"русская сложность": {`{"difficulty":["Простая","сложная"]}`, func(q assistantport.TaskQuery) bool {
			return len(q.Difficulties) == 2 && q.Difficulties[0] == "easy" && q.Difficulties[1] == "hard"
		}},
		"сложности через ,":     {`{"difficulty":"easy, medium"}`, func(q assistantport.TaskQuery) bool { return len(q.Difficulties) == 2 }},
		"теги строкой":          {`{"tags":"string"}`, func(q assistantport.TaskQuery) bool { return len(q.Tags) == 1 && q.Tags[0] == "string" }},
		"tag вместо tags":       {`{"tag":"recursion"}`, func(q assistantport.TaskQuery) bool { return len(q.Tags) == 1 && q.Tags[0] == "recursion" }},
		"my_level":              {`{"my_level":true}`, func(q assistantport.TaskQuery) bool { return q.Level == "mine" && q.Tier == "" }},
		"тир в level":           {`{"level":"k8"}`, func(q assistantport.TaskQuery) bool { return q.Level == "" && q.Tier == "k8" }},
		"level mine по-старому": {`{"level":"mine"}`, func(q assistantport.TaskQuery) bool { return q.Level == "mine" }},
	}
	for name, c := range cases {
		cat := &fakeCatalog{}
		if _, err := NewSearchTasks(cat).Run(context.Background(), assistantport.Actor{}, json.RawMessage(c.args)); err != nil {
			t.Errorf("%s: неожиданная ошибка: %v", name, err)
			continue
		}
		if !c.check(cat.lastQuery) {
			t.Errorf("%s: запрос каталога %+v", name, cat.lastQuery)
		}
	}
}

type fakeCourses struct {
	items  []assistantport.CourseBrief
	detail *assistantport.CourseDetail
}

func (f fakeCourses) SearchCourses(context.Context, assistantport.Actor, string, int) ([]assistantport.CourseBrief, int, error) {
	return f.items, len(f.items), nil
}
func (f fakeCourses) GetCourse(context.Context, assistantport.Actor, int64) (*assistantport.CourseDetail, error) {
	return f.detail, nil
}

var pythonCourse = assistantport.CourseBrief{ID: 3, Title: "Python для начинающих", Branch: "code_judge", State: "live", Lessons: 12, Tasks: 30, Enrolled: true, Progress: 40}

// Курсы: фильтр ветки, карточки с прогрессом, склонение «урок/урока/уроков».
func TestSearchCourses(t *testing.T) {
	devops := assistantport.CourseBrief{ID: 4, Title: "Linux и DevOps", Branch: "ssh_sandbox", State: "live", Lessons: 2, Tasks: 8}
	st := NewSearchCourses(fakeCourses{items: []assistantport.CourseBrief{pythonCourse, devops}})

	res, err := st.Run(context.Background(), assistantport.Actor{}, json.RawMessage(`{}`))
	if err != nil || len(res.Cards) != 2 {
		t.Fatalf("весь каталог: %+v err=%v", res, err)
	}
	if res.Cards[0].Href != "/courses/3" || res.Cards[0].Meta != "Программирование · 12 уроков · пройдено 40%" {
		t.Fatalf("карточка курса: %+v", res.Cards[0])
	}
	if res.Cards[1].Meta != "DevOps · 2 урока" {
		t.Fatalf("склонение или лишнее: %q", res.Cards[1].Meta)
	}

	only, _ := st.Run(context.Background(), assistantport.Actor{}, json.RawMessage(`{"branch":"devops"}`))
	if len(only.Cards) != 1 || only.Cards[0].ID != 4 {
		t.Fatalf("фильтр ветки: %+v", only.Cards)
	}
	var argErr *ArgError
	if _, err := st.Run(context.Background(), assistantport.Actor{}, json.RawMessage(`{"branch":"cobol"}`)); !errors.As(err, &argErr) {
		t.Fatalf("неверная ветка: %v", err)
	}
	empty, _ := NewSearchCourses(fakeCourses{}).Run(context.Background(), assistantport.Actor{}, nil)
	if empty.Summary != "Ничего не найдено" || len(empty.Cards) != 0 {
		t.Fatalf("пусто: %+v", empty)
	}
}

func TestGetCourse(t *testing.T) {
	next := assistantport.LessonBrief{ID: 7, Title: "Циклы", Tasks: 3, Passed: 1}
	cat := fakeCourses{detail: &assistantport.CourseDetail{
		CourseBrief: pythonCourse,
		Lessons:     []assistantport.LessonBrief{{ID: 6, Title: "Переменные", Tasks: 2, Passed: 2}, next},
		NextLesson:  &next,
	}}
	res, err := NewGetCourse(cat).Run(context.Background(), assistantport.Actor{}, json.RawMessage(`{"id":3}`))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"1. Переменные — задач: 2, решено: 2", "2. Циклы — задач: 3, решено: 1", "Продолжить с урока: «Циклы»"} {
		if !strings.Contains(res.Text, want) {
			t.Errorf("в тексте нет %q:\n%s", want, res.Text)
		}
	}
	if len(res.Cards) != 1 || res.Cards[0].Kind != "course" {
		t.Fatalf("карточка: %+v", res.Cards)
	}
	missing, _ := NewGetCourse(fakeCourses{}).Run(context.Background(), assistantport.Actor{}, json.RawMessage(`{"id":9}`))
	if missing.Summary != "Курс не найден" {
		t.Fatalf("несуществующий: %+v", missing)
	}
	var argErr *ArgError
	if _, err := NewGetCourse(cat).Run(context.Background(), assistantport.Actor{}, json.RawMessage(`{}`)); !errors.As(err, &argErr) {
		t.Fatalf("без id: %v", err)
	}
}

type fakeProgress struct{ p *assistantport.Progress }

func (f fakeProgress) MyProgress(context.Context, assistantport.Actor) (*assistantport.Progress, error) {
	return f.p, nil
}

// Сводка прогресса: ранг, остаток до следующего кю, курсы с «продолжить с»;
// карточка курса ведёт прямо в урок.
func TestGetMyProgress(t *testing.T) {
	dan := 1
	next := assistantport.LessonBrief{ID: 7, Title: "Циклы"}
	res, err := NewGetMyProgress(fakeProgress{p: &assistantport.Progress{
		Kyu: 5, Dan: &dan, Points: 120, NextKyuAt: 200, Solved: 14, DuelRating: 1480,
		Courses: []assistantport.CourseProgress{{CourseID: 3, Title: "Python для начинающих", Progress: 40, NextLesson: &next}},
	}}).Run(context.Background(), assistantport.Actor{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"5 кю", "осталось 80", "Дан: 1 (рейтинг дуэлей 1480)", "Решено разных задач: 14", "дальше урок «Циклы»"} {
		if !strings.Contains(res.Text, want) {
			t.Errorf("в тексте нет %q:\n%s", want, res.Text)
		}
	}
	if len(res.Cards) != 1 || res.Cards[0].Href != "/courses/3/lessons/7" {
		t.Fatalf("карточка должна вести в урок: %+v", res.Cards)
	}
	if res.Summary != "5 кю, 120 очков" {
		t.Fatalf("сводка: %q", res.Summary)
	}

	none, _ := NewGetMyProgress(fakeProgress{p: &assistantport.Progress{Kyu: 10}}).Run(context.Background(), assistantport.Actor{}, nil)
	if !strings.Contains(none.Text, "не записан") || len(none.Cards) != 0 {
		t.Fatalf("без курсов: %+v", none)
	}
}
