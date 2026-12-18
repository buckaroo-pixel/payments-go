package postgres

import (
	"context"
	"errors"
	"testing"

	coursesport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/courses/application/port"
	coursesdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/courses/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db/dbtest"
)

// Правка названия, начатая над черновиком, сохраняется уже после того, как
// курс опубликовали: запись отклоняется (ErrConcurrentChange), а не
// возвращает курс в draft — переход live → draft запрещён.
func TestSaveDoesNotRevertConcurrentStateChange(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	repo := NewRepository(pool)

	slug, err := coursesdomain.NewSlug(dbtest.Unique("race"))
	if err != nil {
		t.Fatal(err)
	}
	c, err := coursesdomain.NewCourse(slug, "Курс", "", coursesdomain.TypeCodeJudge)
	if err != nil {
		t.Fatal(err)
	}
	if err := repo.Save(ctx, pool, c); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM core.courses WHERE id = $1`, c.ID()) })

	editor, err := repo.FindByID(ctx, c.ID())
	if err != nil {
		t.Fatal(err)
	}
	publisher, err := repo.FindByID(ctx, c.ID())
	if err != nil {
		t.Fatal(err)
	}
	if err := publisher.Publish(); err != nil {
		t.Fatal(err)
	}
	if err := repo.Save(ctx, pool, publisher); err != nil {
		t.Fatalf("публикация: %v", err)
	}

	if err := editor.Rename("Новое название", ""); err != nil {
		t.Fatal(err)
	}
	if err := repo.Save(ctx, pool, editor); !errors.Is(err, coursesport.ErrConcurrentChange) {
		t.Fatalf("устаревшая правка: %v, ожидали ErrConcurrentChange", err)
	}
	got, err := repo.FindByID(ctx, c.ID())
	if err != nil {
		t.Fatal(err)
	}
	if got.State() != coursesdomain.StateLive {
		t.Fatalf("состояние %s, ожидали live", got.State())
	}

	// Правка перечитанной (актуальной) версии проходит.
	if err := got.Rename("Новое название", ""); err != nil {
		t.Fatal(err)
	}
	if err := repo.Save(ctx, pool, got); err != nil {
		t.Fatalf("правка актуальной версии: %v", err)
	}
}
