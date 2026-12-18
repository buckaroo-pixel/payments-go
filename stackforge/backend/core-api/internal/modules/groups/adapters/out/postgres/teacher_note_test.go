package postgres

import (
	"context"
	"errors"
	"testing"

	groupsport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/groups/application/port"
	groupsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/groups/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db/dbtest"
)

// Вторая заметка той же паре в тот же день (гонка двух отправок, обе
// прошедшие проверку HasNoteToday) — ErrNoteAlreadySentToday; откат первой
// освобождает лимит.
func TestSaveTeacherNoteOnePerDay(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	repo := NewRepository(pool)
	teacher, student := dbtest.User(t, pool), dbtest.User(t, pool)

	first, _ := groupsdomain.NewTeacherNote(teacher, student, "первая")
	if err := repo.SaveTeacherNote(ctx, pool, first); err != nil {
		t.Fatal(err)
	}
	second, _ := groupsdomain.NewTeacherNote(teacher, student, "вторая")
	if err := repo.SaveTeacherNote(ctx, pool, second); !errors.Is(err, groupsport.ErrNoteAlreadySentToday) {
		t.Fatalf("вторая заметка за день: %v, ожидали ErrNoteAlreadySentToday", err)
	}
	if err := repo.DeleteTeacherNote(ctx, first.ID()); err != nil {
		t.Fatal(err)
	}
	third, _ := groupsdomain.NewTeacherNote(teacher, student, "после отката")
	if err := repo.SaveTeacherNote(ctx, pool, third); err != nil {
		t.Fatalf("после отката лимит должен освободиться: %v", err)
	}
}
