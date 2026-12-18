package assistant_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"

	assistantopenaicompat "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/assistant/adapters/out/openaicompat"
	assistantcommand "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/assistant/application/command"
	assistantport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/assistant/application/port"
	assistanttool "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/assistant/application/tool"
)

type stubCatalog struct{}

func (stubCatalog) SearchTasks(context.Context, assistantport.Actor, assistantport.TaskQuery) ([]assistantport.TaskBrief, int, error) {
	return nil, 0, nil
}
func (stubCatalog) GetTask(context.Context, assistantport.Actor, int64) (*assistantport.TaskDetail, error) {
	return nil, nil
}

type stubCourses struct{}

func (stubCourses) SearchCourses(context.Context, assistantport.Actor, string, int) ([]assistantport.CourseBrief, int, error) {
	return nil, 0, nil
}
func (stubCourses) GetCourse(context.Context, assistantport.Actor, int64) (*assistantport.CourseDetail, error) {
	return nil, nil
}

type stubProgress struct{}

func (stubProgress) MyProgress(context.Context, assistantport.Actor) (*assistantport.Progress, error) {
	return nil, nil
}

type stubKnowledge struct{}

func (stubKnowledge) SearchChunks(context.Context, string, int) ([]assistantport.KnowledgeChunk, error) {
	return nil, nil
}

// Живой прогон: насколько надёжно выбранная модель вызывает нужные
// инструменты (и не вызывает лишних). Нужен поднятый движок, в CI пропускается:
//
//	OPENAICOMPAT_TEST=1 OPENAICOMPAT_URL=... OPENAICOMPAT_MODEL=... [OPENAICOMPAT_API_KEY=...] \
//	  go test -run TestToolCallingLive -v ./internal/modules/assistant/
//
// Системный промпт и описания инструментов — настоящие, поэтому прогон
// повторяют при каждой смене модели, промпта или набора инструментов: ниже
// порога модель для агента не годится. Каждый вопрос идёт OPENAICOMPAT_EVAL_RUNS
// раз (по умолчанию 3) — модели недетерминированы.
func TestToolCallingLive(t *testing.T) {
	if os.Getenv("OPENAICOMPAT_TEST") != "1" {
		t.Skip("OPENAICOMPAT_TEST не задан — пропускаем живой прогон вызова инструментов")
	}
	llm := assistantopenaicompat.New(os.Getenv("OPENAICOMPAT_URL"), os.Getenv("OPENAICOMPAT_API_KEY"), os.Getenv("OPENAICOMPAT_MODEL"))
	if llm == nil {
		t.Fatal("OPENAICOMPAT_URL/OPENAICOMPAT_MODEL не заданы")
	}
	reg := assistanttool.NewRegistry(
		assistanttool.NewSearchKnowledge(stubKnowledge{}),
		assistanttool.NewSearchTasks(stubCatalog{}),
		assistanttool.NewGetTask(stubCatalog{}),
		assistanttool.NewSearchCourses(stubCourses{}),
		assistanttool.NewGetCourse(stubCourses{}),
		assistanttool.NewGetMyProgress(stubProgress{}),
	)
	system := assistantcommand.BuildSystemPrompt(nil, true)

	// want == "" — инструмент вызывать не нужно. args — проверка аргументов
	// вызова (если задана): верный ли набор фильтров модель собрала из вопроса.
	cases := []struct {
		ask, want string
		args      func(map[string]any) bool
	}{
		{"Как считаются очки додзё?", "search_knowledge", nil},
		{"Как работают дуэли и рейтинг Эло?", "search_knowledge", nil},
		{"Как сдать решение задачи?", "search_knowledge", nil},
		{"Найди простую задачу по рекурсии", "search_tasks", func(a map[string]any) bool {
			return mentions(a, "рекурс") && listHas(a["difficulty"], "easy")
		}},
		{"Подбери мне нерешённые задачи по DevOps", "search_tasks", func(a map[string]any) bool {
			return a["branch"] == "devops" && a["unsolved_only"] == true
		}},
		{"Дай несколько задач моего уровня", "search_tasks", func(a map[string]any) bool {
			return a["my_level"] == true || a["level"] == "mine"
		}},
		{"Какие есть сложные задачи на строки?", "search_tasks", func(a map[string]any) bool {
			return (listHas(a["difficulty"], "hard") || listHas(a["difficulty"], "expert")) && mentions(a, "строк")
		}},
		{"Покажи условие задачи с id 5", "get_task", func(a map[string]any) bool {
			id, _ := a["id"].(float64)
			return id == 5
		}},
		{"Какие у вас есть курсы?", "search_courses", nil},
		{"Есть курс по DevOps?", "search_courses", func(a map[string]any) bool {
			return a["branch"] == "devops" || mentions(a, "devops")
		}},
		{"Расскажи про курс с id 3", "get_course", func(a map[string]any) bool {
			id, _ := a["id"].(float64)
			return id == 3
		}},
		{"Какой у меня ранг?", "get_my_progress", nil},
		{"Что мне делать дальше?", "get_my_progress", nil},
		{"Объясни, что такое рекурсия", "", nil},
		{"Что такое сложность O(n log n)?", "", nil},
		{"Привет!", "", nil},
		{"Как работает бинарный поиск?", "", nil},
	}
	runs := 3
	if v := os.Getenv("OPENAICOMPAT_EVAL_RUNS"); v != "" {
		if n, err := json.Number(v).Int64(); err == nil && n > 0 {
			runs = int(n)
		}
	}

	ok, total := 0, 0
	argOK, argTotal := 0, 0
	for _, c := range cases {
		hits := 0
		for i := 0; i < runs; i++ {
			res, err := llm.StreamTurn(context.Background(), assistantport.CompletionRequest{
				System:   system,
				Messages: []assistantport.CompletionMessage{{Role: "user", Content: c.ask}},
				Tools:    reg.Specs(),
			}, func(string) error { return nil })
			if err != nil {
				t.Logf("%q: ошибка движка: %v", c.ask, err)
				continue
			}
			got := ""
			if len(res.ToolCalls) > 0 {
				got = res.ToolCalls[0].Name
				if !json.Valid([]byte(res.ToolCalls[0].Arguments)) {
					got += " (невалидные аргументы)"
				}
			}
			if got == c.want {
				hits++
				if c.args != nil {
					argTotal++
					var args map[string]any
					if json.Unmarshal([]byte(res.ToolCalls[0].Arguments), &args) == nil && c.args(args) {
						argOK++
					} else {
						t.Logf("  аргументы не те: %s", res.ToolCalls[0].Arguments)
					}
				}
			}
		}
		total += runs
		ok += hits
		t.Logf("%-55s ожидали %-17q верно %d/%d", c.ask, c.want, hits, runs)
	}
	rate := float64(ok) / float64(total)
	t.Logf("ВЫБОР ИНСТРУМЕНТА: %d/%d (%.0f%%)", ok, total, rate*100)
	if rate < 0.75 {
		t.Errorf("модель выбирает нужный инструмент в %.0f%% случаев — ниже порога 75%%", rate*100)
	}
	if argTotal > 0 {
		argRate := float64(argOK) / float64(argTotal)
		t.Logf("АРГУМЕНТЫ ВЫЗОВА (среди верно выбранных): %d/%d (%.0f%%)", argOK, argTotal, argRate*100)
		if argRate < 0.75 {
			t.Errorf("аргументы вызовов верны в %.0f%% случаев — ниже порога 75%%", argRate*100)
		}
	}
}

// mentions — есть ли подстрока (без учёта регистра) в query или тегах вызова.
func mentions(args map[string]any, sub string) bool {
	hay := strings.ToLower(fmt.Sprint(args["query"], " ", args["tags"]))
	return strings.Contains(hay, sub)
}

// listHas — есть ли строка want в значении из JSON: и в списке, и в одиночной
// строке (инструмент читает обе формы).
func listHas(v any, want string) bool {
	if one, ok := v.(string); ok {
		return strings.EqualFold(one, want)
	}
	list, _ := v.([]any)
	for _, it := range list {
		if it == want {
			return true
		}
	}
	return false
}

// fixedCatalog отдаёт заданные задачи — для сквозного прогона цикла агента.
type fixedCatalog struct {
	items  []assistantport.TaskBrief
	detail *assistantport.TaskDetail
}

func (c fixedCatalog) SearchTasks(context.Context, assistantport.Actor, assistantport.TaskQuery) ([]assistantport.TaskBrief, int, error) {
	return c.items, len(c.items), nil
}

func (c fixedCatalog) GetTask(context.Context, assistantport.Actor, int64) (*assistantport.TaskDetail, error) {
	return c.detail, nil
}

// fixedPlatform отдаёт курсы и прогресс с известными значениями.
type fixedPlatform struct{}

var pythonCourse = assistantport.CourseBrief{ID: 3, Title: "Python для начинающих", Branch: "code_judge", State: "live", Lessons: 12, Tasks: 30, Enrolled: true, Progress: 40}

func (fixedPlatform) SearchCourses(context.Context, assistantport.Actor, string, int) ([]assistantport.CourseBrief, int, error) {
	return []assistantport.CourseBrief{pythonCourse}, 1, nil
}
func (fixedPlatform) GetCourse(context.Context, assistantport.Actor, int64) (*assistantport.CourseDetail, error) {
	return nil, nil
}
func (fixedPlatform) MyProgress(context.Context, assistantport.Actor) (*assistantport.Progress, error) {
	next := assistantport.LessonBrief{ID: 7, Title: "Циклы"}
	return &assistantport.Progress{Kyu: 7, Points: 140, NextKyuAt: 200, Solved: 9, DuelRating: 1200,
		Courses: []assistantport.CourseProgress{{CourseID: 3, Title: "Python для начинающих", Progress: 40, NextLesson: &next}}}, nil
}

// Сквозной живой прогон цикла агента: вопрос → вызов инструмента → результат
// возвращается модели → итоговый ответ. Проверяет то, чего не видит
// TestToolCallingLive: пользуется ли модель найденным (называет задачи из
// результата), а не отвечает мимо. Каталог — заглушка с известными названиями.
// Запуск тот же, что у TestToolCallingLive.
func TestAgentLoopLive(t *testing.T) {
	if os.Getenv("OPENAICOMPAT_TEST") != "1" {
		t.Skip("OPENAICOMPAT_TEST не задан — пропускаем сквозной живой прогон агента")
	}
	llm := assistantopenaicompat.New(os.Getenv("OPENAICOMPAT_URL"), os.Getenv("OPENAICOMPAT_API_KEY"), os.Getenv("OPENAICOMPAT_MODEL"))
	if llm == nil {
		t.Fatal("OPENAICOMPAT_URL/OPENAICOMPAT_MODEL не заданы")
	}
	factorial := assistantport.TaskBrief{ID: 21, Title: "Факториал через рекурсию", Branch: "code_judge", Difficulty: "easy", Tier: "9 кю", Points: 10, State: "new"}
	reverse := assistantport.TaskBrief{ID: 22, Title: "Разворот строки", Branch: "code_judge", Difficulty: "easy", Tier: "8 кю", Points: 10, State: "new"}
	devops := assistantport.TaskBrief{ID: 31, Title: "Освободить занятый порт", Branch: "ssh_sandbox", Difficulty: "medium", Tier: "6 кю", Points: 20, State: "new"}
	cat := fixedCatalog{
		items:  []assistantport.TaskBrief{factorial, reverse, devops},
		detail: &assistantport.TaskDetail{TaskBrief: reverse, Description: "Напишите программу, которая читает строку и выводит её в обратном порядке."},
	}
	reg := assistanttool.NewRegistry(
		assistanttool.NewSearchKnowledge(stubKnowledge{}),
		assistanttool.NewSearchTasks(cat),
		assistanttool.NewGetTask(cat),
		assistanttool.NewSearchCourses(fixedPlatform{}),
		assistanttool.NewGetCourse(fixedPlatform{}),
		assistanttool.NewGetMyProgress(fixedPlatform{}),
	)
	system := assistantcommand.BuildSystemPrompt(nil, true)

	cases := []struct {
		ask   string
		check func(answer string) bool
		note  string
	}{
		{"Найди простую задачу по рекурсии", func(a string) bool {
			return strings.Contains(a, "Факториал") || strings.Contains(a, "Разворот")
		}, "назвать найденную задачу"},
		{"Подбери нерешённые задачи по DevOps", func(a string) bool { return strings.Contains(a, "порт") }, "назвать найденную задачу"},
		{"Какие у вас есть курсы?", func(a string) bool { return strings.Contains(a, "Python") }, "назвать найденный курс"},
		{"Какой у меня ранг и что делать дальше?", func(a string) bool { return strings.Contains(a, "7") && strings.Contains(strings.ToLower(a), "кю") }, "назвать ранг (7 кю)"},
		{"Покажи условие задачи с id 22", func(a string) bool {
			return strings.Contains(strings.ToLower(a), "обратн") || strings.Contains(strings.ToLower(a), "перевер") || strings.Contains(strings.ToLower(a), "разворот")
		}, "пересказать условие"},
	}
	runs := 3
	ok, total := 0, 0
	for _, c := range cases {
		hits := 0
		for i := 0; i < runs; i++ {
			messages := []assistantport.CompletionMessage{{Role: "user", Content: c.ask}}
			answer := ""
			for round := 0; round < 4; round++ {
				req := assistantport.CompletionRequest{System: system, Messages: messages}
				if round < 3 {
					req.Tools = reg.Specs()
				}
				res, err := llm.StreamTurn(context.Background(), req, func(string) error { return nil })
				if err != nil {
					t.Logf("%q: ошибка движка: %v", c.ask, err)
					break
				}
				if len(res.ToolCalls) == 0 || len(req.Tools) == 0 {
					answer = res.Text
					break
				}
				messages = append(messages, assistantport.CompletionMessage{Role: "assistant", Content: res.Text, ToolCalls: res.ToolCalls})
				for _, call := range res.ToolCalls {
					text := "Ошибка: неизвестный инструмент"
					if tl, found := reg.Get(call.Name); found {
						if r, err := tl.Run(context.Background(), assistantport.Actor{UserID: 1}, json.RawMessage(call.Arguments)); err != nil {
							text = "Ошибка: " + err.Error()
						} else {
							text = r.Text
						}
					}
					messages = append(messages, assistantport.CompletionMessage{Role: assistantport.RoleTool, ToolCallID: call.ID, Content: text})
				}
			}
			if strings.TrimSpace(answer) != "" && c.check(answer) {
				hits++
			} else {
				t.Logf("  ответ не прошёл проверку (%s): %q", c.note, answer)
			}
		}
		total += runs
		ok += hits
		t.Logf("%-45s %s: %d/%d", c.ask, c.note, hits, runs)
	}
	rate := float64(ok) / float64(total)
	t.Logf("СКВОЗНОЙ ЦИКЛ: %d/%d (%.0f%%)", ok, total, rate*100)
	if rate < 0.75 {
		t.Fatalf("итоговый ответ опирается на найденное в %.0f%% случаев — ниже порога 75%%", rate*100)
	}
}
