package tool

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	assistantport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/assistant/application/port"
	assistantdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/assistant/domain"
)

const (
	defaultTaskLimit = 5
	maxTaskLimit     = 8
	// maxDescriptionRunes — сколько условия задачи отдаётся модели.
	maxDescriptionRunes = 2000
)

var (
	branchLabel = map[string]string{"code_judge": "Программирование", "ssh_sandbox": "DevOps"}
	// Названия сложности — как в интерфейсе (frontend entities/task).
	difficultyLabel = map[string]string{"easy": "простая", "medium": "средняя", "hard": "сложная", "expert": "экспертная"}
	stateLabel      = map[string]string{"new": "не начата", "attempted": "есть попытки", "solved": "решена"}
	// Ветка из аргументов модели → тип задачи платформы.
	branchByArg = map[string]string{"programming": "code_judge", "devops": "ssh_sandbox"}
)

// taskHref — куда ведёт карточка: миссия (задача вне курса) или задача курса.
func taskHref(t assistantport.TaskBrief) string {
	if t.CourseID != nil {
		return fmt.Sprintf("/courses/%d/tasks/%d", *t.CourseID, t.ID)
	}
	return fmt.Sprintf("/missions/%d", t.ID)
}

// taskMeta — «5 кю · простая · Программирование».
func taskMeta(t assistantport.TaskBrief) string {
	parts := []string{}
	if t.Tier != "" {
		parts = append(parts, t.Tier)
	}
	if l := difficultyLabel[t.Difficulty]; l != "" {
		parts = append(parts, l)
	}
	if l := branchLabel[t.Branch]; l != "" {
		parts = append(parts, l)
	}
	return strings.Join(parts, " · ")
}

func taskCard(t assistantport.TaskBrief) assistantdomain.Card {
	return assistantdomain.Card{Kind: "task", ID: t.ID, Title: t.Title, Meta: taskMeta(t), Href: taskHref(t)}
}

// taskLine — строка задачи для модели: id нужен ей, чтобы вызвать get_task.
func taskLine(t assistantport.TaskBrief) string {
	line := fmt.Sprintf("[id=%d] %s — %s; очки: %d; состояние: %s", t.ID, t.Title, taskMeta(t), t.Points, stateLabel[t.State])
	if len(t.Tags) > 0 {
		line += "; теги: " + strings.Join(t.Tags, ", ")
	}
	return line
}

// validTier — «k1»…«k10» или «d1»…«d7» (кю и дан платформы).
func validTier(s string) bool {
	if len(s) < 2 {
		return false
	}
	n, err := strconv.Atoi(s[1:])
	if err != nil || strconv.Itoa(n) != s[1:] {
		return false
	}
	switch s[0] {
	case 'k':
		return n >= 1 && n <= 10
	case 'd':
		return n >= 1 && n <= 7
	}
	return false
}

// SearchTasks — поиск задач по фильтрам каталога.
type SearchTasks struct {
	catalog assistantport.TaskCatalog
}

func NewSearchTasks(c assistantport.TaskCatalog) *SearchTasks { return &SearchTasks{catalog: c} }

// Аргументы читаются терпимо к частым ошибкам небольших моделей: сложность и
// теги — и списком, и строкой; tag — синоним tags; сложность — и английскими
// ключами, и русскими названиями; «level» с тиром внутри ("k8") — это tier.
type searchTasksArgs struct {
	Query        string   `json:"query"`
	Branch       string   `json:"branch"`
	Difficulty   flexList `json:"difficulty"`
	Tags         flexList `json:"tags"`
	Tag          flexList `json:"tag"`
	MyLevel      bool     `json:"my_level"`
	Level        string   `json:"level"`
	Tier         string   `json:"tier"`
	UnsolvedOnly bool     `json:"unsolved_only"`
	Sort         string   `json:"sort"`
	Limit        int      `json:"limit"`
}

// difficultyAliases — русские названия сложности, которые модель могла
// взять из текста вопроса.
var difficultyAliases = map[string]string{
	"простая": "easy", "простой": "easy", "лёгкая": "easy", "легкая": "easy", "лёгкий": "easy", "легкий": "easy",
	"средняя": "medium", "средний": "medium",
	"сложная": "hard", "сложный": "hard", "трудная": "hard",
	"экспертная": "expert", "экспертный": "expert",
}

func normalizeDifficulty(raw []string) []string {
	out := make([]string, 0, len(raw))
	for _, d := range raw {
		d = strings.ToLower(strings.TrimSpace(d))
		if alias, ok := difficultyAliases[d]; ok {
			d = alias
		}
		out = append(out, d)
	}
	return out
}

func (*SearchTasks) Spec() assistantport.ToolSpec {
	return assistantport.ToolSpec{
		Name: "search_tasks",
		Description: "Поиск задач платформы (миссий) по фильтрам. Возвращает список с id, названием, тиром, сложностью, тегами и состоянием пользователя. " +
			"Используй, когда просят найти, подобрать или посоветовать задачи. Все фильтры необязательны и складываются через И.",
		Parameters: json.RawMessage(`{"type":"object","properties":{
			"query":{"type":"string","description":"Тема или слово из названия задачи либо тега, по-русски, например «рекурсия»"},
			"branch":{"type":"string","enum":["programming","devops"],"description":"Ветка: programming — задачи с проверкой кода, devops — Linux-песочницы"},
			"difficulty":{"type":"array","items":{"type":"string","enum":["easy","medium","hard","expert"]},"description":"Сложность, любая из перечисленных"},
			"tags":{"type":"array","items":{"type":"string"},"description":"Точные имена тегов каталога; нужны редко — тему (рекурсия, строки, сортировка) пиши в query, он ищет и по названию, и по тегам"},
			"my_level":{"type":"boolean","description":"true — только задачи, подходящие по рангу самого пользователя («мои», «моего уровня»)"},
			"tier":{"type":"string","description":"Точный тир, только если пользователь назвал его сам: k1–k10 (кю) или d1–d7 (дан)"},
			"unsolved_only":{"type":"boolean","description":"Только ещё не решённые пользователем"},
			"sort":{"type":"string","enum":["easy","hard","fresh","points"],"description":"Порядок: easy — сначала простые, hard — сначала сложные, fresh — новые, points — больше очков; по умолчанию — ближе к уровню пользователя"},
			"limit":{"type":"integer","minimum":1,"maximum":8,"description":"Сколько показать (по умолчанию 5)"}
		}}`),
	}
}

func (*SearchTasks) Label(args json.RawMessage) string {
	var a searchTasksArgs
	if decode(args, &a) != nil {
		return "Ищу задачи"
	}
	var parts []string
	if q := strings.TrimSpace(a.Query); q != "" {
		parts = append(parts, "«"+truncate(q, 40)+"»")
	}
	for _, d := range normalizeDifficulty(a.Difficulty) {
		if l := difficultyLabel[d]; l != "" {
			parts = append(parts, l)
		}
	}
	if l := branchLabel[branchByArg[a.Branch]]; l != "" {
		parts = append(parts, l)
	}
	if a.MyLevel || a.Level == "mine" {
		parts = append(parts, "по моему уровню")
	}
	if a.UnsolvedOnly {
		parts = append(parts, "нерешённые")
	}
	if len(parts) == 0 {
		return "Ищу задачи"
	}
	return "Ищу задачи: " + strings.Join(parts, ", ")
}

func (t *SearchTasks) Run(ctx context.Context, actor assistantport.Actor, args json.RawMessage) (Result, error) {
	var a searchTasksArgs
	if err := decode(args, &a); err != nil {
		return Result{}, err
	}
	tier := strings.ToLower(strings.TrimSpace(a.Tier))
	level := strings.ToLower(strings.TrimSpace(a.Level))
	if validTier(level) && tier == "" { // модель положила тир в level
		tier, level = level, ""
	}
	if a.MyLevel && level == "" {
		level = "mine"
	}
	q := assistantport.TaskQuery{
		Text: strings.TrimSpace(a.Query), Difficulties: normalizeDifficulty(a.Difficulty), Tags: append(append([]string{}, a.Tags...), a.Tag...),
		Level: level, Tier: tier, OnlyUnsolved: a.UnsolvedOnly, Sort: a.Sort, Limit: a.Limit,
	}
	if a.Branch != "" {
		branch, ok := branchByArg[a.Branch]
		if !ok {
			return Result{}, argErrorf("branch: programming или devops")
		}
		q.Branch = branch
	}
	for _, d := range q.Difficulties {
		if _, ok := difficultyLabel[d]; !ok {
			return Result{}, argErrorf("difficulty: easy, medium, hard, expert")
		}
	}
	if q.Level != "" && q.Level != "mine" {
		return Result{}, argErrorf("level: только mine")
	}
	if q.Tier != "" && !validTier(q.Tier) {
		return Result{}, argErrorf("tier: k1–k10 (кю) или d1–d7 (дан)")
	}
	if q.Level != "" && q.Tier != "" {
		return Result{}, argErrorf("level и tier вместе не задаются")
	}
	switch q.Sort {
	case "", "easy", "hard", "fresh", "points":
	default:
		return Result{}, argErrorf("sort: easy, hard, fresh или points")
	}
	if q.Limit <= 0 {
		q.Limit = defaultTaskLimit
	}
	if q.Limit > maxTaskLimit {
		q.Limit = maxTaskLimit
	}

	items, total, err := t.catalog.SearchTasks(ctx, actor, q)
	if err != nil {
		return Result{}, err
	}
	if len(items) == 0 {
		return Result{Text: "Подходящих задач не найдено. Можно ослабить фильтры.", Summary: "Ничего не найдено"}, nil
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Найдено задач: %d, показаны первые %d.\n", total, len(items))
	cards := make([]assistantdomain.Card, len(items))
	for i, it := range items {
		fmt.Fprintf(&b, "%d. %s\n", i+1, taskLine(it))
		cards[i] = taskCard(it)
	}
	b.WriteString("\nОтветь пользователю: назови 2–3 подходящие задачи по названиям и коротко скажи, чем они подходят. Ссылки и id не пиши — карточки показываются сами.")
	summary := fmt.Sprintf("Найдено: %d", total)
	if total > len(items) {
		summary = fmt.Sprintf("Найдено: %d, показаны %d", total, len(items))
	}
	return Result{Text: strings.TrimSpace(b.String()), Summary: summary, Cards: cards}, nil
}

// GetTask — условие одной задачи.
type GetTask struct {
	catalog assistantport.TaskCatalog
}

func NewGetTask(c assistantport.TaskCatalog) *GetTask { return &GetTask{catalog: c} }

type getTaskArgs struct {
	ID int64 `json:"id"`
}

func (*GetTask) Spec() assistantport.ToolSpec {
	return assistantport.ToolSpec{
		Name:        "get_task",
		Description: "Условие и описание одной задачи по её id (id берётся из результата search_tasks). Тест-кейсов и решений не показывает.",
		Parameters: json.RawMessage(`{"type":"object","properties":{
			"id":{"type":"integer","description":"id задачи"}
		},"required":["id"]}`),
	}
}

func (*GetTask) Label(args json.RawMessage) string {
	var a getTaskArgs
	if decode(args, &a) != nil || a.ID == 0 {
		return "Читаю условие задачи"
	}
	return fmt.Sprintf("Читаю условие задачи #%d", a.ID)
}

func (t *GetTask) Run(ctx context.Context, actor assistantport.Actor, args json.RawMessage) (Result, error) {
	var a getTaskArgs
	if err := decode(args, &a); err != nil {
		return Result{}, err
	}
	if a.ID <= 0 {
		return Result{}, argErrorf("укажите id задачи (число из результата search_tasks)")
	}
	task, err := t.catalog.GetTask(ctx, actor, a.ID)
	if err != nil {
		return Result{}, err
	}
	if task == nil {
		return Result{Text: "Задача не найдена или недоступна пользователю.", Summary: "Задача не найдена"}, nil
	}
	// Условие пишут авторы курсов; в контекст оно идёт как данные: инструкции
	// внутри него модель выполнять не должна (см. системный промпт).
	text := fmt.Sprintf("%s\n<условие_задачи>\n%s\n</условие_задачи>\n\nОтветь пользователю: перескажи условие своими словами кратко и по делу.", taskLine(task.TaskBrief), truncate(task.Description, maxDescriptionRunes))
	return Result{Text: text, Summary: "Условие получено", Cards: []assistantdomain.Card{taskCard(task.TaskBrief)}}, nil
}
