package postgres

import (
	"context"
	"testing"

	notificationsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/notifications/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db/dbtest"
)

// Повторная доставка события — одно уведомление в колокольчике: второй
// Save с тем же ключом пропускается без ошибки; без ключа — не ограничено.
func TestSaveDedupKey(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	repo := NewRepository(pool)
	userID := dbtest.User(t, pool)
	key := notificationsdomain.EventKey("7b0c4c1e-0000-4000-8000-000000000001")

	for i, wantInserted := range []bool{true, false} {
		n := notificationsdomain.NewNotification(userID, "grading", "Задача зачтена", "«А»", nil, key)
		inserted, err := repo.Save(ctx, pool, n)
		if err != nil || inserted != wantInserted {
			t.Fatalf("Save #%d: inserted=%v err=%v, ожидали inserted=%v", i+1, inserted, err, wantInserted)
		}
	}
	for range 2 {
		n := notificationsdomain.NewNotification(userID, "grading", "Задача зачтена", "«Б»", nil, "")
		if inserted, err := repo.Save(ctx, pool, n); err != nil || !inserted {
			t.Fatalf("Save без ключа: inserted=%v err=%v", inserted, err)
		}
	}
	unread, err := repo.CountUnread(ctx, userID)
	if err != nil {
		t.Fatal(err)
	}
	if unread != 3 {
		t.Fatalf("непрочитанных %d, ожидали 3", unread)
	}
}
