package command

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	assistantport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/assistant/application/port"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/assistant/application/tool"
	assistantdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/assistant/domain"
)

const (
	// maxToolRounds — сколько раз за ответ модель может обратиться к
	// инструментам. После лимита она получает ещё один запрос без инструментов
	// и обязана ответить текстом по уже найденному.
	maxToolRounds = 5
	// toolTimeout — потолок одного вызова инструмента.
	toolTimeout = 10 * time.Second
	// maxToolResultRunes — сколько результата инструмента видит модель.
	maxToolResultRunes = 6000
)

// runAgent — цикл агента: модель отвечает текстом и/или просит вызвать
// инструменты; вызовы исполняются, их результаты возвращаются модели, и так
// до ответа без вызовов. Текст всех обращений склеивается в один ответ (между
// обращениями — пустая строка), шаги возвращаются в порядке выполнения.
// Ошибка инструмента модели возвращается текстом — она может поправить
// аргументы; ход от этого не падает.
func (s *Service) runAgent(ctx context.Context, actor assistantport.Actor, req assistantport.CompletionRequest, stream Stream) (string, []assistantdomain.Step, error) {
	var full strings.Builder
	steps := []assistantdomain.Step{}
	messages := req.Messages

	for round := 0; ; round++ {
		turn := req
		turn.Messages = messages
		if s.tools.Len() > 0 && round < maxToolRounds {
			turn.Tools = s.tools.Specs()
		} else {
			turn.Tools = nil
		}

		// После вызовов инструментов текст хода сначала копится и проверяется:
		// небольшие модели иногда отвечают обрывком вроде названия инструмента.
		// Такой ответ пользователь не увидит — будет повтор, а при неудаче
		// запасной текст. Первый ход (до инструментов) стримится сразу.
		checked := len(steps) > 0
		onDelta := stream.delta
		var held strings.Builder
		if checked {
			onDelta = func(d string) error { held.WriteString(d); return nil }
		}
		res, err := s.streamWithRetry(ctx, turn, onDelta)
		if err != nil {
			return "", nil, err
		}
		if checked {
			if len(res.ToolCalls) == 0 || len(turn.Tools) == 0 {
				text, err := s.finalAnswer(ctx, turn, res.Text, steps, stream)
				if err != nil {
					return "", nil, err
				}
				full.WriteString(text)
				break
			}
			if err := stream.delta(held.String()); err != nil {
				return "", nil, fmt.Errorf("клиент отключился: %w", err)
			}
		}
		full.WriteString(res.Text)
		// Без инструментов в запросе вызовов быть не должно; если модель всё же
		// их прислала (лимит исчерпан), игнорируем — иначе цикл не кончится.
		if len(res.ToolCalls) == 0 || len(turn.Tools) == 0 {
			break
		}

		messages = append(messages, assistantport.CompletionMessage{
			Role: assistantdomain.RoleAssistant, Content: res.Text, ToolCalls: res.ToolCalls,
		})
		for _, call := range res.ToolCalls {
			step, modelText, err := s.runTool(ctx, actor, call, stream)
			if err != nil {
				return "", nil, err
			}
			steps = append(steps, step)
			messages = append(messages, assistantport.CompletionMessage{
				Role: assistantport.RoleTool, ToolCallID: call.ID, Content: modelText,
			})
		}
		// Текст до вызова и текст после — разные абзацы одного ответа.
		if strings.TrimSpace(full.String()) != "" {
			full.WriteString("\n\n")
			if err := stream.delta("\n\n"); err != nil {
				return "", nil, fmt.Errorf("клиент отключился: %w", err)
			}
		}
	}
	return full.String(), steps, nil
}

// finalAnswer проверяет итоговый текст после вызовов инструментов, при
// необходимости повторяет запрос с напоминанием и в крайнем случае подставляет
// запасной текст; готовый текст отправляет клиенту одним куском.
func (s *Service) finalAnswer(ctx context.Context, turn assistantport.CompletionRequest, text string, steps []assistantdomain.Step, stream Stream) (string, error) {
	if s.brokenAnswer(text) {
		retry := turn
		retry.Tools = nil
		retry.System += "\n\nОтветь пользователю связным текстом по найденному инструментами. Не пиши названия инструментов и служебные слова."
		var held strings.Builder
		res, err := s.streamWithRetry(ctx, retry, func(d string) error { held.WriteString(d); return nil })
		switch {
		case err != nil && ctx.Err() != nil:
			return "", err
		case err == nil && !s.brokenAnswer(res.Text):
			text = res.Text
		default:
			text = fallbackAnswer(steps)
		}
	}
	if err := stream.delta(text); err != nil {
		return "", fmt.Errorf("клиент отключился: %w", err)
	}
	return text, nil
}

// brokenAnswer — ответ явно негодный: пустой, обрывок или протёкший вызов
// инструмента (название инструмента, служебные слова модели).
func (s *Service) brokenAnswer(text string) bool {
	t := strings.TrimSpace(text)
	if len([]rune(t)) < 15 {
		return true
	}
	lower := strings.ToLower(t)
	for _, name := range s.tools.Names() {
		if strings.Contains(lower, name) {
			return true
		}
	}
	return strings.Contains(lower, "functioning") || strings.Contains(lower, "<tool")
}

// fallbackAnswer — запасной текст, если модель не смогла связно ответить по
// результатам: карточки найденного пользователь всё равно видит выше.
func fallbackAnswer(steps []assistantdomain.Step) string {
	for _, st := range steps {
		if len(st.Cards) > 0 {
			return "Вот что нашлось по вашему запросу — смотрите карточки выше."
		}
	}
	return "Не удалось сформулировать ответ по найденному. Попробуйте переформулировать вопрос."
}

// runTool исполняет один вызов: сообщает интерфейсу о начале, находит
// инструмент, запускает его с таймаутом и от имени пользователя, сообщает об
// итоге. Возвращает шаг для сохранения и текст для модели. Ошибка — только
// если оборвалась связь с клиентом; сбой самого инструмента — это шаг со
// статусом error и пояснением для модели.
func (s *Service) runTool(ctx context.Context, actor assistantport.Actor, call assistantport.ToolCall, stream Stream) (assistantdomain.Step, string, error) {
	t, known := s.tools.Get(call.Name)
	args := []byte(call.Arguments)

	label := "Вызываю " + call.Name
	if known {
		label = t.Label(args)
	}
	if err := stream.stepStart(call.ID, call.Name, label); err != nil {
		return assistantdomain.Step{}, "", fmt.Errorf("клиент отключился: %w", err)
	}

	step := assistantdomain.Step{ID: call.ID, Name: call.Name, Label: label, Status: assistantdomain.StepDone, Cards: []assistantdomain.Card{}}
	var modelText string
	switch {
	case !known:
		step.Status, step.Summary = assistantdomain.StepError, "Неизвестный инструмент"
		modelText = fmt.Sprintf("Ошибка: инструмента %q нет. Доступные: %s.", call.Name, s.toolNames())
	default:
		runCtx, cancel := context.WithTimeout(ctx, toolTimeout)
		res, err := t.Run(runCtx, actor, args)
		cancel()
		if err != nil {
			var argErr *tool.ArgError
			if !errors.As(err, &argErr) {
				log.Printf("инструмент Stacky %s: %v", call.Name, err)
			}
			step.Status, step.Summary = assistantdomain.StepError, "Не удалось выполнить"
			modelText = "Ошибка: " + errorText(err)
			break
		}
		step.Summary = res.Summary
		if res.Cards != nil {
			step.Cards = res.Cards
		}
		modelText = truncateRunes(res.Text, maxToolResultRunes)
	}

	if err := stream.stepDone(step); err != nil {
		return assistantdomain.Step{}, "", fmt.Errorf("клиент отключился: %w", err)
	}
	return step, modelText, nil
}

func (s *Service) toolNames() string {
	var names []string
	for _, spec := range s.tools.Specs() {
		names = append(names, spec.Name)
	}
	return strings.Join(names, ", ")
}

// errorText — текст ошибки инструмента для модели. Сбой таймаута и внутренние
// ошибки не раскрывают деталей.
func errorText(err error) string {
	if errors.Is(err, context.DeadlineExceeded) {
		return "инструмент не ответил вовремя, попробуйте ещё раз или иначе"
	}
	var argErr *tool.ArgError
	if errors.As(err, &argErr) {
		return argErr.Error()
	}
	return "внутренняя ошибка платформы, повторите позже"
}

func truncateRunes(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max]) + "…"
}
