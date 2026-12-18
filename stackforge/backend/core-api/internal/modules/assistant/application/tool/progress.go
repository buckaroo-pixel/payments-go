package tool

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	assistantport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/assistant/application/port"
	assistantdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/assistant/domain"
)

// GetMyProgress — сводка самого пользователя: ранг, очки, решённое, курсы в
// процессе и с какого урока продолжать. Без аргументов: смотрит всегда
// на текущего пользователя, чужой прогресс агенту недоступен.
type GetMyProgress struct {
	progress assistantport.ProgressReader
}

func NewGetMyProgress(p assistantport.ProgressReader) *GetMyProgress {
	return &GetMyProgress{progress: p}
}

func (*GetMyProgress) Spec() assistantport.ToolSpec {
	return assistantport.ToolSpec{
		Name: "get_my_progress",
		Description: "Прогресс самого пользователя: ранг (кю/дан), очки додзё и сколько до следующего кю, сколько задач решено, рейтинг дуэлей, " +
			"курсы в процессе и с какого урока продолжать. Используй для вопросов «какой у меня ранг», «что мне делать дальше», «где я остановился».",
		Parameters: json.RawMessage(`{"type":"object","properties":{}}`),
	}
}

func (*GetMyProgress) Label(json.RawMessage) string { return "Смотрю ваш прогресс" }

func (t *GetMyProgress) Run(ctx context.Context, actor assistantport.Actor, _ json.RawMessage) (Result, error) {
	p, err := t.progress.MyProgress(ctx, actor)
	if err != nil {
		return Result{}, err
	}
	if p == nil {
		return Result{Text: "Сведений о прогрессе нет.", Summary: "Нет данных"}, nil
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Ранг: %d кю, очков додзё: %d", p.Kyu, p.Points)
	if p.NextKyuAt > 0 {
		fmt.Fprintf(&b, " (до следующего кю нужно %d очков, осталось %d)", p.NextKyuAt, max(0, p.NextKyuAt-p.Points))
	}
	b.WriteString(".\n")
	if p.Dan != nil {
		fmt.Fprintf(&b, "Дан: %d (рейтинг дуэлей %d).\n", *p.Dan, p.DuelRating)
	} else {
		fmt.Fprintf(&b, "Дана пока нет, рейтинг дуэлей %d.\n", p.DuelRating)
	}
	fmt.Fprintf(&b, "Решено разных задач: %d.\n", p.Solved)

	var cards []assistantdomain.Card
	if len(p.Courses) == 0 {
		b.WriteString("На курсы пользователь не записан.\n")
	} else {
		b.WriteString("Курсы пользователя:\n")
		for _, c := range p.Courses {
			line := fmt.Sprintf("- %s: пройдено %d%%", c.Title, c.Progress)
			card := assistantdomain.Card{Kind: "course", ID: c.CourseID, Title: c.Title, Meta: fmt.Sprintf("пройдено %d%%", c.Progress), Href: courseHref(c.CourseID)}
			if c.NextLesson != nil {
				line += fmt.Sprintf(", дальше урок «%s»", c.NextLesson.Title)
				card.Meta += " · дальше: " + truncate(c.NextLesson.Title, 40)
				card.Href = fmt.Sprintf("/courses/%d/lessons/%d", c.CourseID, c.NextLesson.ID)
			}
			b.WriteString(line + "\n")
			cards = append(cards, card)
		}
	}
	b.WriteString("\nОтветь пользователю по этим данным: назови ранг, сколько осталось до следующего, и предложи следующий шаг (урок курса или задачи по уровню). Ничего не выдумывай сверх этих данных.")
	return Result{Text: b.String(), Summary: fmt.Sprintf("%d кю, %d очков", p.Kyu, p.Points), Cards: cards}, nil
}
