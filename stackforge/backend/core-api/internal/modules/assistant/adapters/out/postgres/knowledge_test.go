package postgres_test

import (
	"context"
	"testing"

	assistantpostgres "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/assistant/adapters/out/postgres"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db/dbtest"
)

func TestSearchChunksRanksBySimilarity(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	repo := assistantpostgres.NewKnowledgeRepository(pool)

	titleA := dbtest.Unique("Дуэли на платформе")
	titleB := dbtest.Unique("Лидерборд и сезоны")
	if _, err := pool.Exec(ctx, `
		INSERT INTO core.assistant_knowledge_chunks (title, content) VALUES
			($1, 'Дуэль — вызов один на один, статусы pending active finished declined cancelled expired'),
			($2, 'Лидерборд — две лестницы, очки додзё и рейтинг Эло, сезон — календарный месяц')`,
		titleA, titleB); err != nil {
		t.Fatalf("seed: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM core.assistant_knowledge_chunks WHERE title IN ($1, $2)`, titleA, titleB)
	})

	chunks, err := repo.SearchChunks(ctx, "расскажи про статусы дуэли pending active finished", 1)
	if err != nil {
		t.Fatalf("SearchChunks: %v", err)
	}
	if len(chunks) != 1 || chunks[0].Title != titleA {
		t.Fatalf("top chunk = %+v, ожидали %q", chunks, titleA)
	}
}
