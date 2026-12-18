package postgres

import (
	"encoding/json"
	"fmt"

	assistantdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/assistant/domain"
)

// Формат шагов в JSONB — собственные структуры адаптера, а не доменные типы:
// имена полей на диске не должны зависеть от переименований в домене.
type cardJSON struct {
	Kind  string `json:"kind"`
	ID    int64  `json:"id"`
	Title string `json:"title"`
	Meta  string `json:"meta"`
	Href  string `json:"href"`
}

type stepJSON struct {
	ID      string     `json:"id"`
	Name    string     `json:"name"`
	Label   string     `json:"label"`
	Status  string     `json:"status"`
	Summary string     `json:"summary"`
	Cards   []cardJSON `json:"cards"`
}

func marshalSteps(steps []assistantdomain.Step) ([]byte, error) {
	out := make([]stepJSON, len(steps))
	for i, s := range steps {
		cards := make([]cardJSON, len(s.Cards))
		for j, c := range s.Cards {
			cards[j] = cardJSON{Kind: c.Kind, ID: c.ID, Title: c.Title, Meta: c.Meta, Href: c.Href}
		}
		out[i] = stepJSON{ID: s.ID, Name: s.Name, Label: s.Label, Status: string(s.Status), Summary: s.Summary, Cards: cards}
	}
	raw, err := json.Marshal(out)
	if err != nil {
		return nil, fmt.Errorf("сборка шагов сообщения: %w", err)
	}
	return raw, nil
}

func unmarshalSteps(raw []byte) ([]assistantdomain.Step, error) {
	if len(raw) == 0 {
		return []assistantdomain.Step{}, nil
	}
	var in []stepJSON
	if err := json.Unmarshal(raw, &in); err != nil {
		return nil, fmt.Errorf("разбор шагов сообщения: %w", err)
	}
	steps := make([]assistantdomain.Step, len(in))
	for i, s := range in {
		cards := make([]assistantdomain.Card, len(s.Cards))
		for j, c := range s.Cards {
			cards[j] = assistantdomain.Card{Kind: c.Kind, ID: c.ID, Title: c.Title, Meta: c.Meta, Href: c.Href}
		}
		steps[i] = assistantdomain.Step{ID: s.ID, Name: s.Name, Label: s.Label, Status: assistantdomain.StepStatus(s.Status), Summary: s.Summary, Cards: cards}
	}
	return steps, nil
}
