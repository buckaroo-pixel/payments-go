package tool

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	assistantport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/assistant/application/port"
)

// SearchKnowledge — поиск по справке о платформе (ранги, дуэли, додзё, сдача
// решений, песочницы). Справка — единственный источник правил платформы:
// модель обязана опираться на неё, а не на догадки.
type SearchKnowledge struct {
	knowledge assistantport.KnowledgeSearch
}

func NewSearchKnowledge(k assistantport.KnowledgeSearch) *SearchKnowledge {
	return &SearchKnowledge{knowledge: k}
}

const knowledgeLimit = 4

type knowledgeArgs struct {
	Query string `json:"query"`
}

func (*SearchKnowledge) Spec() assistantport.ToolSpec {
	return assistantport.ToolSpec{
		Name:        "search_knowledge",
		Description: "Поиск в справке о платформе StackForge: как устроены ранги (кю/дан), дуэли, додзё и очки, сезоны и лидерборд, сдача решений, SSH-песочницы, профиль. Используй для вопросов о правилах и устройстве платформы.",
		Parameters: json.RawMessage(`{"type":"object","properties":{
			"query":{"type":"string","description":"О чём спросить справку, своими словами, например: «как считаются очки додзё»"}
		},"required":["query"]}`),
	}
}

func (*SearchKnowledge) Label(args json.RawMessage) string {
	var a knowledgeArgs
	if decode(args, &a) != nil || strings.TrimSpace(a.Query) == "" {
		return "Ищу в справке платформы"
	}
	return "Ищу в справке: " + truncate(a.Query, 60)
}

func (t *SearchKnowledge) Run(ctx context.Context, _ assistantport.Actor, args json.RawMessage) (Result, error) {
	var a knowledgeArgs
	if err := decode(args, &a); err != nil {
		return Result{}, err
	}
	a.Query = strings.TrimSpace(a.Query)
	if a.Query == "" {
		return Result{}, argErrorf("укажите query — о чём искать в справке")
	}
	chunks, err := t.knowledge.SearchChunks(ctx, a.Query, knowledgeLimit)
	if err != nil {
		return Result{}, err
	}
	if len(chunks) == 0 {
		return Result{Text: "В справке ничего не найдено.", Summary: "Ничего не найдено"}, nil
	}
	var b strings.Builder
	for _, c := range chunks {
		fmt.Fprintf(&b, "### %s\n%s\n\n", c.Title, truncate(c.Content, 1500))
	}
	b.WriteString("Ответь пользователю своими словами по этой справке. Если нужного в ней нет — так и скажи, не выдумывай.")
	return Result{Text: strings.TrimSpace(b.String()), Summary: fmt.Sprintf("Найдено фрагментов справки: %d", len(chunks))}, nil
}
