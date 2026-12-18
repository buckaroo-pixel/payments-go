package postgres

import (
	"context"
	"testing"

	submissionsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/submissions/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db/dbtest"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/scope"
)

// Язык решения сохраняется вместе с сабмитом и возвращается на чтении;
// у сабмита без кода языка нет. История попыток — только свои.
func TestSubmissionLanguageRoundTripAndOwnHistory(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	repo := NewRepository(pool)
	tx := db.NewTransactor(pool)
	userID, otherID, taskID := dbtest.User(t, pool), dbtest.User(t, pool), dbtest.Task(t, pool)

	code := "print(1)"
	withLang := submissionsdomain.NewSubmission(taskID, userID, &code, true)
	withLang.SetLanguage(62)
	withLang.Complete(submissionsdomain.StatusFailed, "")
	noLang := submissionsdomain.NewSubmission(taskID, userID, nil, false)
	noLang.Complete(submissionsdomain.StatusPassed, "")
	foreign := submissionsdomain.NewSubmission(taskID, otherID, &code, false)
	foreign.Complete(submissionsdomain.StatusPassed, "")
	for _, s := range []*submissionsdomain.Submission{withLang, noLang, foreign} {
		if err := tx.WithinTx(ctx, func(q db.Querier) error { return repo.Save(ctx, q, s) }); err != nil {
			t.Fatal(err)
		}
	}

	got, err := repo.FindByID(ctx, withLang.ID())
	if err != nil {
		t.Fatal(err)
	}
	if got.LanguageID() == nil || *got.LanguageID() != 62 {
		t.Fatalf("язык %v, ожидали 62", got.LanguageID())
	}
	got, err = repo.FindByID(ctx, noLang.ID())
	if err != nil {
		t.Fatal(err)
	}
	if got.LanguageID() != nil {
		t.Fatalf("у сабмита без кода языка быть не должно, получили %d", *got.LanguageID())
	}

	history, total, err := repo.ListByTask(ctx, taskID, &userID, scope.Filter{}, nil, 20, 0)
	if err != nil {
		t.Fatal(err)
	}
	if total != 2 || len(history) != 2 || history[0].ID() != noLang.ID() {
		t.Fatalf("история: %d попыток (total %d), ожидали две свои, новые сверху", len(history), total)
	}
}

// Ограничение преподавателя: в списке и в total только студенты из набора;
// пустой набор не показывает ничего, без ограничения видно всех.
func TestListByTaskRestrictedToStudents(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	repo := NewRepository(pool)
	tx := db.NewTransactor(pool)
	mine, other, taskID := dbtest.User(t, pool), dbtest.User(t, pool), dbtest.Task(t, pool)

	for _, uid := range []int64{mine, other} {
		sub := submissionsdomain.NewSubmission(taskID, uid, nil, false)
		sub.Complete(submissionsdomain.StatusPassed, "")
		if err := tx.WithinTx(ctx, func(q db.Querier) error { return repo.Save(ctx, q, sub) }); err != nil {
			t.Fatal(err)
		}
	}

	check := func(name string, only scope.Filter, want int) {
		t.Helper()
		list, total, err := repo.ListByTask(ctx, taskID, nil, only, nil, 20, 0)
		if err != nil {
			t.Fatal(err)
		}
		if len(list) != want || total != want {
			t.Errorf("%s: %d сабмитов (total %d), ожидали %d", name, len(list), total, want)
		}
	}
	check("без ограничения", scope.Filter{}, 2)
	check("только свой", scope.Filter{Restrict: true, IDs: []int64{mine}}, 1)
	check("пустой набор", scope.Filter{Restrict: true, IDs: nil}, 0)
	check("пустой непустой срез", scope.Filter{Restrict: true, IDs: []int64{}}, 0)
}
