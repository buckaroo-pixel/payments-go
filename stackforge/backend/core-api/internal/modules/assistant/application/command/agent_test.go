package command

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	assistantport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/assistant/application/port"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/assistant/application/tool"
	assistantdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/assistant/domain"
)

// scriptedLLM отвечает по сценарию: i-е обращение получает i-й результат;
// запросы запоминаются для проверок.
type scriptedLLM struct {
	script []assistantport.TurnResult
	reqs   []assistantport.CompletionRequest
}

func (l *scriptedLLM) StreamTurn(_ context.Context, req assistantport.CompletionRequest, onDelta func(string) error) (assistantport.TurnResult, error) {
	l.reqs = append(l.reqs, req)
	i := len(l.reqs) - 1
	if i >= len(l.script) {
		i = len(l.script) - 1
	}
	res := l.script[i]
	if res.Text != "" {
		if err := onDelta(res.Text); err != nil {
			return assistantport.TurnResult{}, err
		}
	}
	return res, nil
}

// fakeTool — инструмент с заданным результатом или ошибкой.
type fakeTool struct {
	name string
	res  tool.Result
	err  error
	got  json.RawMessage
}

func (f *fakeTool) Spec() assistantport.ToolSpec {
	return assistantport.ToolSpec{Name: f.name, Description: "d", Parameters: json.RawMessage(`{"type":"object"}`)}
}
func (f *fakeTool) Label(json.RawMessage) string { return "Делаю " + f.name }
func (f *fakeTool) Run(_ context.Context, _ assistantport.Actor, args json.RawMessage) (tool.Result, error) {
	f.got = args
	return f.res, f.err
}

func agentSetup(t *testing.T, llm assistantport.LLM, tools ...tool.Tool) (*Service, *assistantdomain.Thread, *fakeRepo) {
	t.Helper()
	repo := newFakeRepo()
	th := assistantdomain.NewThread(1)
	if err := repo.SaveThread(context.Background(), nil, th); err != nil {
		t.Fatal(err)
	}
	s := NewService(repo, fakeTx{}, llm, &fakeKnowledge{})
	if len(tools) > 0 {
		s.WithTools(tool.NewRegistry(tools...))
	}
	return s, th, repo
}

// Ход с инструментом: события идут в порядке «шаг начат → шаг завершён»,
// результат инструмента уходит модели следующим обращением, ответ склеивается
// из текстов обращений, шаги сохраняются с сообщением.
func TestAgentToolRound(t *testing.T) {
	search := &fakeTool{name: "search_tasks", res: tool.Result{
		Text: "Найдено 1: [id=5] Рекурсия", Summary: "Найдено: 1",
		Cards: []assistantdomain.Card{{Kind: "task", ID: 5, Title: "Рекурсия", Href: "/missions/5"}},
	}}
	llm := &scriptedLLM{script: []assistantport.TurnResult{
		{Text: "Сейчас поищу.", ToolCalls: []assistantport.ToolCall{{ID: "c1", Name: "search_tasks", Arguments: `{"query":"рекурсия"}`}}},
		{Text: "Вот подходящая задача."},
	}}
	s, th, repo := agentSetup(t, llm, search)

	var events []string
	var deltas strings.Builder
	turn, err := s.SendMessage(context.Background(), 1, th.ID(), "найди задачу про рекурсию", Stream{
		Delta:     func(d string) error { deltas.WriteString(d); return nil },
		StepStart: func(id, name, label string) error { events = append(events, "start:"+id+":"+label); return nil },
		StepDone:  func(st assistantdomain.Step) error { events = append(events, "done:"+st.ID+":"+st.Summary); return nil },
	})
	if err != nil {
		t.Fatal(err)
	}

	if got := strings.Join(events, "|"); got != "start:c1:Делаю search_tasks|done:c1:Найдено: 1" {
		t.Fatalf("события: %s", got)
	}
	if string(search.got) != `{"query":"рекурсия"}` {
		t.Fatalf("аргументы инструмента: %s", search.got)
	}
	if turn.Assistant.Content() != "Сейчас поищу.\n\nВот подходящая задача." || deltas.String() != "Сейчас поищу.\n\nВот подходящая задача." {
		t.Fatalf("ответ: %q, стрим: %q", turn.Assistant.Content(), deltas.String())
	}
	steps := turn.Assistant.Steps()
	if len(steps) != 1 || steps[0].Status != assistantdomain.StepDone || len(steps[0].Cards) != 1 || steps[0].Cards[0].ID != 5 {
		t.Fatalf("шаги: %+v", steps)
	}
	if saved := repo.messages[th.ID()]; len(saved) != 2 || len(saved[1].Steps()) != 1 {
		t.Fatal("шаги не сохранены вместе с сообщением")
	}

	// Первое обращение несло инструменты; второе — историю с вызовом и результатом.
	if len(llm.reqs) != 2 || len(llm.reqs[0].Tools) != 1 {
		t.Fatalf("запросов %d, tools в первом %d", len(llm.reqs), len(llm.reqs[0].Tools))
	}
	second := llm.reqs[1].Messages
	n := len(second)
	if second[n-2].Role != assistantdomain.RoleAssistant || len(second[n-2].ToolCalls) != 1 {
		t.Fatalf("в истории нет вызова инструмента: %+v", second[n-2])
	}
	if second[n-1].Role != assistantport.RoleTool || second[n-1].ToolCallID != "c1" || second[n-1].Content != "Найдено 1: [id=5] Рекурсия" {
		t.Fatalf("в истории нет результата инструмента: %+v", second[n-1])
	}
}

// Неизвестный инструмент и сбои инструмента — шаг со статусом error; модель
// получает пояснение и продолжает, ход не падает. Внутренние ошибки модели не
// раскрываются.
func TestAgentToolFailures(t *testing.T) {
	broken := &fakeTool{name: "search_tasks", err: errors.New("pq: connection refused to 10.0.0.5")}
	llm := &scriptedLLM{script: []assistantport.TurnResult{
		{ToolCalls: []assistantport.ToolCall{
			{ID: "a", Name: "no_such_tool", Arguments: "{}"},
			{ID: "b", Name: "search_tasks", Arguments: "{}"},
		}},
		{Text: "Не получилось найти."},
	}}
	s, th, _ := agentSetup(t, llm, broken)

	turn, err := s.SendMessage(context.Background(), 1, th.ID(), "найди", Stream{})
	if err != nil {
		t.Fatal(err)
	}
	steps := turn.Assistant.Steps()
	if len(steps) != 2 || steps[0].Status != assistantdomain.StepError || steps[1].Status != assistantdomain.StepError {
		t.Fatalf("шаги: %+v", steps)
	}
	second := llm.reqs[1].Messages
	n := len(second)
	if !strings.Contains(second[n-2].Content, "no_such_tool") {
		t.Fatalf("модель не узнала о неизвестном инструменте: %q", second[n-2].Content)
	}
	if strings.Contains(second[n-1].Content, "10.0.0.5") || !strings.Contains(second[n-1].Content, "внутренняя ошибка") {
		t.Fatalf("внутренняя ошибка утекла модели: %q", second[n-1].Content)
	}
}

// Модель, которая зациклилась на вызовах, упирается в лимит: последнее
// обращение идёт без инструментов и заканчивается текстом.
func TestAgentRoundLimit(t *testing.T) {
	loop := assistantport.TurnResult{ToolCalls: []assistantport.ToolCall{{ID: "x", Name: "search_tasks", Arguments: "{}"}}}
	llm := &scriptedLLM{script: []assistantport.TurnResult{loop, loop, loop, loop, loop, {Text: "Итог: задачи найдены, выбирайте любую."}}}
	s, th, _ := agentSetup(t, llm, &fakeTool{name: "search_tasks", res: tool.Result{Text: "r", Summary: "s"}})

	turn, err := s.SendMessage(context.Background(), 1, th.ID(), "найди", Stream{})
	if err != nil {
		t.Fatal(err)
	}
	if turn.Assistant.Content() != "Итог: задачи найдены, выбирайте любую." {
		t.Fatalf("ответ: %q", turn.Assistant.Content())
	}
	if len(llm.reqs) != maxToolRounds+1 {
		t.Fatalf("обращений к модели %d, ожидали %d", len(llm.reqs), maxToolRounds+1)
	}
	if last := llm.reqs[len(llm.reqs)-1]; len(last.Tools) != 0 {
		t.Fatal("последнее обращение должно идти без инструментов")
	}
}

// Без реестра инструментов запрос к модели не несёт tools — прежнее поведение.
func TestAgentWithoutTools(t *testing.T) {
	llm := &scriptedLLM{script: []assistantport.TurnResult{{Text: "ответ"}}}
	s, th, _ := agentSetup(t, llm)
	turn, err := s.SendMessage(context.Background(), 1, th.ID(), "привет", Stream{})
	if err != nil || turn.Assistant.Content() != "ответ" || len(turn.Assistant.Steps()) != 0 {
		t.Fatalf("turn=%+v err=%v", turn, err)
	}
	if len(llm.reqs[0].Tools) != 0 {
		t.Fatal("инструменты не подключены, а в запросе они есть")
	}
	if strings.Contains(llm.reqs[0].System, "search_tasks") {
		t.Fatal("правила инструментов попали в промпт без инструментов")
	}
}

// Негодный ответ после инструментов (обрывок, протёкшее имя инструмента) не
// доходит до пользователя: идёт один повтор, а при неудаче — запасной текст.
func TestAgentBrokenFinalAnswer(t *testing.T) {
	search := &fakeTool{name: "search_tasks", res: tool.Result{Text: "r", Summary: "s", Cards: []assistantdomain.Card{{Kind: "task", ID: 1, Title: "T", Href: "/missions/1"}}}}
	call := assistantport.TurnResult{ToolCalls: []assistantport.ToolCall{{ID: "x", Name: "search_tasks", Arguments: "{}"}}}

	t.Run("повтор исправляет", func(t *testing.T) {
		llm := &scriptedLLM{script: []assistantport.TurnResult{call, {Text: " functioning search_tasks"}, {Text: "Нашёл подходящую задачу — она ниже."}}}
		s, th, _ := agentSetup(t, llm, search)
		var streamed strings.Builder
		turn, err := s.SendMessage(context.Background(), 1, th.ID(), "найди", Stream{Delta: func(d string) error { streamed.WriteString(d); return nil }})
		if err != nil {
			t.Fatal(err)
		}
		if turn.Assistant.Content() != "Нашёл подходящую задачу — она ниже." || streamed.String() != turn.Assistant.Content() {
			t.Fatalf("ответ=%q стрим=%q", turn.Assistant.Content(), streamed.String())
		}
		if strings.Contains(streamed.String(), "functioning") {
			t.Fatal("негодный ответ дошёл до клиента")
		}
		if len(llm.reqs[2].Tools) != 0 || !strings.Contains(llm.reqs[2].System, "Не пиши названия инструментов") {
			t.Fatal("повтор должен идти без инструментов и с напоминанием")
		}
	})

	t.Run("повтор не помог — запасной текст", func(t *testing.T) {
		llm := &scriptedLLM{script: []assistantport.TurnResult{call, {Text: "search_tasks"}, {Text: "ok"}}}
		s, th, _ := agentSetup(t, llm, search)
		turn, err := s.SendMessage(context.Background(), 1, th.ID(), "найди", Stream{})
		if err != nil {
			t.Fatal(err)
		}
		if turn.Assistant.Content() != "Вот что нашлось по вашему запросу — смотрите карточки выше." {
			t.Fatalf("запасной ответ: %q", turn.Assistant.Content())
		}
	})
}
