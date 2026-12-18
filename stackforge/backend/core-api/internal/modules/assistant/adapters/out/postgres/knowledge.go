package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	assistantport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/assistant/application/port"
)

// KnowledgeRepository — pg_trgm-поиск по базе знаний платформы, тот же
// приём ранжирования, что у coursesquery.Search (GET /search):
// similarity() по pg_trgm, без векторной БД (CLAUDE.md, принцип 7).
//
// Без кандидат-ограничивающего WHERE (ILIKE/% оператор), в отличие от
// courses.Search — таблица на порядки меньше каталога курсов (десятки
// чанков, не тысячи), полного скана по similarity() достаточно для MVP;
// если база знаний разрастётся, здесь стоит добавить такой же
// WHERE title % $1 OR content % $1 фильтр по GIN-индексу перед ранжированием.
type KnowledgeRepository struct {
	pool *pgxpool.Pool
}

func NewKnowledgeRepository(pool *pgxpool.Pool) *KnowledgeRepository {
	return &KnowledgeRepository{pool: pool}
}

var _ assistantport.KnowledgeSearch = (*KnowledgeRepository)(nil)

func (r *KnowledgeRepository) SearchChunks(ctx context.Context, query string, limit int) ([]assistantport.KnowledgeChunk, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT title, content
		FROM core.assistant_knowledge_chunks
		ORDER BY greatest(similarity(title, $1), similarity(content, $1)) DESC
		LIMIT $2`, query, limit)
	if err != nil {
		return nil, fmt.Errorf("поиск по базе знаний Stacky: %w", err)
	}
	defer rows.Close()

	list := make([]assistantport.KnowledgeChunk, 0, limit)
	for rows.Next() {
		var c assistantport.KnowledgeChunk
		if err := rows.Scan(&c.Title, &c.Content); err != nil {
			return nil, fmt.Errorf("чтение чанка базы знаний: %w", err)
		}
		list = append(list, c)
	}
	return list, rows.Err()
}
