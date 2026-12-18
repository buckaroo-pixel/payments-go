package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	assistantport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/assistant/application/port"
)

// SuggestionRepository — подсказки-вопросы из core.assistant_suggestions.
type SuggestionRepository struct {
	pool *pgxpool.Pool
}

func NewSuggestionRepository(pool *pgxpool.Pool) *SuggestionRepository {
	return &SuggestionRepository{pool: pool}
}

var _ assistantport.SuggestionSource = (*SuggestionRepository)(nil)

// RandomSuggestions: внутри темы вопросы перемешиваются и нумеруются, затем
// порядок «номер в теме, случайно» — сначала по одному случайному вопросу от
// каждой темы (темы тоже в случайном порядке), потом по второму и т.д. Таблица
// маленькая (десятки строк), полного скана достаточно.
func (r *SuggestionRepository) RandomSuggestions(ctx context.Context, limit int) ([]string, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT text FROM (
			SELECT text, row_number() OVER (PARTITION BY topic ORDER BY random()) AS rn
			FROM core.assistant_suggestions
		) s
		ORDER BY rn, random()
		LIMIT $1`, limit)
	if err != nil {
		return nil, fmt.Errorf("подсказки Stacky: %w", err)
	}
	defer rows.Close()
	out := make([]string, 0, limit)
	for rows.Next() {
		var text string
		if err := rows.Scan(&text); err != nil {
			return nil, fmt.Errorf("подсказки Stacky: %w", err)
		}
		out = append(out, text)
	}
	return out, rows.Err()
}
