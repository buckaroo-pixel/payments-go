package postgres

import (
	"context"
	"sync"
	"testing"

	commentsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/comments/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db/dbtest"
)

// Двойная отправка комментария (в том числе одновременная) — одна строка;
// другой текст — новый комментарий.
func TestSaveDeduplicatesRepeatedComment(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	repo := NewRepository(pool)
	tx := db.NewTransactor(pool)
	userID, taskID := dbtest.User(t, pool), dbtest.Task(t, pool)
	var subID int64
	if err := pool.QueryRow(ctx, `INSERT INTO core.submissions (task_id, user_id, status, dry_run) VALUES ($1, $2, 'passed', false) RETURNING id`,
		taskID, userID).Scan(&subID); err != nil {
		t.Fatal(err)
	}

	save := func(text string) int64 {
		c, err := commentsdomain.NewComment(taskID, userID, subID, text)
		if err != nil {
			t.Fatal(err)
		}
		if err := tx.WithinTx(ctx, func(q db.Querier) error { return repo.Save(ctx, q, c) }); err != nil {
			t.Errorf("Save: %v", err)
		}
		return c.ID()
	}

	var wg sync.WaitGroup
	ids := make([]int64, 3)
	for i := range ids {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ids[i] = save("решил через два указателя")
		}()
	}
	wg.Wait()
	if ids[0] == 0 || ids[1] != ids[0] || ids[2] != ids[0] {
		t.Fatalf("комментарии %v — ожидали один", ids)
	}
	if other := save("а можно и хешем"); other == ids[0] {
		t.Fatal("другой текст должен быть новым комментарием")
	}
	list, err := repo.ListHeads(ctx, taskID)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 {
		t.Fatalf("комментариев %d, ожидали 2", len(list))
	}
}
