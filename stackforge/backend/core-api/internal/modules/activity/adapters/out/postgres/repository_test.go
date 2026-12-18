package postgres

import (
	"context"
	"testing"
	"time"

	activitydomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/activity/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db/dbtest"
)

// Уникальный ключ (user_id, dedup_key) — повторная запись того же факта
// (повторная доставка события) не дописывает строку, а строки без ключа
// (старые) не ограничены.
func TestSaveDedupKey(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	repo := NewRepository(pool)
	userID := dbtest.User(t, pool)
	otherID := dbtest.User(t, pool)

	first := activitydomain.NewEntry(userID, activitydomain.KindLessonClosed, "закрыт урок «А»", "", activitydomain.LessonKey(9))
	inserted, err := repo.Save(ctx, pool, first)
	if err != nil || !inserted || first.ID() == 0 {
		t.Fatalf("первая запись: inserted=%v id=%d err=%v", inserted, first.ID(), err)
	}
	again := activitydomain.NewEntry(userID, activitydomain.KindLessonClosed, "закрыт урок «А»", "", activitydomain.LessonKey(9))
	inserted, err = repo.Save(ctx, pool, again)
	if err != nil || inserted {
		t.Fatalf("повтор с тем же ключом: inserted=%v err=%v, ожидали пропуск без ошибки", inserted, err)
	}
	// Тот же ключ у другого пользователя — свой факт.
	other := activitydomain.NewEntry(otherID, activitydomain.KindLessonClosed, "закрыт урок «А»", "", activitydomain.LessonKey(9))
	if inserted, err := repo.Save(ctx, pool, other); err != nil || !inserted {
		t.Fatalf("тот же ключ у другого пользователя: inserted=%v err=%v", inserted, err)
	}
	for range 2 {
		noKey := activitydomain.NewEntry(userID, activitydomain.KindDuelPlayed, "дуэль сыграна — ничья", "", "")
		if inserted, err := repo.Save(ctx, pool, noKey); err != nil || !inserted {
			t.Fatalf("строка без ключа: inserted=%v err=%v", inserted, err)
		}
	}
	_, total, err := repo.ListByUser(ctx, userID, 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if total != 3 {
		t.Fatalf("строк у пользователя %d, ожидали 3 (урок один раз + две без ключа)", total)
	}
}

// События дня: сегодняшние записи находятся по сегодняшней дате UTC и не
// попадают в соседний день.
func TestListByUserDay(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	repo := NewRepository(pool)
	userID := dbtest.User(t, pool)

	for range 2 {
		e := activitydomain.NewEntry(userID, activitydomain.KindDuelPlayed, "дуэль сыграна — ничья", "", "")
		if _, err := repo.Save(ctx, pool, e); err != nil {
			t.Fatal(err)
		}
	}
	today := time.Now().UTC()
	list, total, err := repo.ListByUserDay(ctx, userID, today, 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if total != 2 || len(list) != 2 {
		t.Fatalf("за сегодня total=%d len=%d, ожидали 2", total, len(list))
	}
	_, total, err = repo.ListByUserDay(ctx, userID, today.AddDate(0, 0, -1), 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if total != 0 {
		t.Fatalf("за вчера total=%d, ожидали 0", total)
	}
}
