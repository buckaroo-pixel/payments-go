// Package tool — инструменты агента Stacky: то, что модель может вызвать, чтобы
// узнать о платформе. Каждый инструмент — один файл с описанием для модели
// (Spec), подписью для интерфейса (Label) и исполнением (Run). Данные
// платформы инструменты берут только через порты модуля (application/port),
// от имени пользователя и только читая.
package tool

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	assistantport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/assistant/application/port"
	assistantdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/assistant/domain"
)

// Result — итог инструмента. Text читает модель (коротко, с обрезкой),
// Summary и Cards видит пользователь в шаге («Найдено 5» и карточки задач).
type Result struct {
	Text    string
	Summary string
	Cards   []assistantdomain.Card
}

// Tool — один инструмент агента.
type Tool interface {
	Spec() assistantport.ToolSpec
	// Label — подпись шага для интерфейса по аргументам вызова, пока он
	// выполняется: «Ищу задачи: рекурсия». Аргументы могут быть невалидными.
	Label(args json.RawMessage) string
	// Run исполняет вызов. Ошибка возвращается модели текстом (она может
	// поправить аргументы), поэтому сообщение должно быть понятным.
	Run(ctx context.Context, actor assistantport.Actor, args json.RawMessage) (Result, error)
}

// Registry — набор инструментов, доступных агенту.
type Registry struct {
	byName map[string]Tool
	order  []Tool
}

func NewRegistry(tools ...Tool) *Registry {
	r := &Registry{byName: make(map[string]Tool, len(tools))}
	for _, t := range tools {
		r.byName[t.Spec().Name] = t
		r.order = append(r.order, t)
	}
	return r
}

// Specs — описания инструментов для запроса к модели.
func (r *Registry) Specs() []assistantport.ToolSpec {
	specs := make([]assistantport.ToolSpec, len(r.order))
	for i, t := range r.order {
		specs[i] = t.Spec()
	}
	return specs
}

func (r *Registry) Get(name string) (Tool, bool) {
	t, ok := r.byName[name]
	return t, ok
}

// Names — имена инструментов (для проверки ответа модели на «протёкшие» вызовы).
func (r *Registry) Names() []string {
	if r == nil {
		return nil
	}
	names := make([]string, len(r.order))
	for i, t := range r.order {
		names[i] = t.Spec().Name
	}
	return names
}

// Len — сколько инструментов (0 — агент без инструментов).
func (r *Registry) Len() int {
	if r == nil {
		return 0
	}
	return len(r.order)
}

// truncate обрезает текст по символам: результат инструмента не должен
// раздувать контекст модели.
func truncate(s string, max int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= max {
		return string(r)
	}
	return string(r[:max]) + "…"
}

// ArgError — ошибка аргументов вызова (модель ошиблась): её текст безопасно
// вернуть модели, чтобы она поправила вызов. Любая другая ошибка инструмента —
// сбой платформы, подробности которого модели не нужны.
type ArgError struct{ msg string }

func (e *ArgError) Error() string { return e.msg }

func argErrorf(format string, a ...any) error { return &ArgError{msg: fmt.Sprintf(format, a...)} }

// decode разбирает аргументы вызова; пустые — как «{}».
func decode(args json.RawMessage, into any) error {
	if len(strings.TrimSpace(string(args))) == 0 {
		return nil
	}
	if err := json.Unmarshal(args, into); err != nil {
		return argErrorf("аргументы вызова — не валидный JSON по схеме инструмента: %v", err)
	}
	return nil
}

// flexList — список строк, который модель может прислать и массивом, и одной
// строкой (в том числе «a, b»): небольшие модели путают форму. Читаем
// терпимо — смысл вызова понятен, ломать ход из-за формы незачем.
type flexList []string

func (l *flexList) UnmarshalJSON(b []byte) error {
	var list []string
	if err := json.Unmarshal(b, &list); err == nil {
		*l = list
		return nil
	}
	var one string
	if err := json.Unmarshal(b, &one); err != nil {
		return fmt.Errorf("ожидался список строк или строка")
	}
	*l = nil
	for _, part := range strings.Split(one, ",") {
		if part = strings.TrimSpace(part); part != "" {
			*l = append(*l, part)
		}
	}
	return nil
}
