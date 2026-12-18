package postgres

import (
	"context"
	"fmt"
	"testing"
	"time"
)

// Рейтинг "как было" на момент — значение "после" из последней завершённой
// рейтинговой дуэли участника строго раньше момента; товарищеские дуэли и
// дуэли без снимка рейтинга (ничья) не считаются, а кто не сыграл до
// момента ни одной — в лестнице отсутствует.
func TestRatingsAsOfTakesLatestSnapshotBeforeCutoff(t *testing.T) {
	ctx := context.Background()
	pool := testPool(t)
	repo := NewRepository(pool)
	unique := time.Now().UnixNano()

	newUser := func(name string) int64 {
		var id int64
		if err := pool.QueryRow(ctx, `INSERT INTO core.users (email, password_hash) VALUES ($1,'x') RETURNING id`,
			fmt.Sprintf("asof-%s-%d@example.com", name, unique)).Scan(&id); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM core.users WHERE id = $1`, id) })
		return id
	}
	a, b, c := newUser("a"), newUser("b"), newUser("c")
	var taskID int64
	if err := pool.QueryRow(ctx, `INSERT INTO core.tasks (slug, title, difficulty, type) VALUES ($1,'t','easy','code_judge') RETURNING id`,
		fmt.Sprintf("asof-task-%d", unique)).Scan(&taskID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM core.tasks WHERE id = $1`, taskID) })

	at := func(day int) time.Time { return time.Date(2001, 6, day, 12, 0, 0, 0, time.UTC) }
	duel := func(ch, op int64, mode string, winner *int64, chAfter, opAfter *int, finished time.Time) {
		if _, err := pool.Exec(ctx, `
			INSERT INTO core.duels (task_id, challenger_id, opponent_id, mode, status, winner_id, started_at, finished_at,
				challenger_rating_before, challenger_rating_after, opponent_rating_before, opponent_rating_after)
			VALUES ($1,$2,$3,$4,'finished',$5,$6,$6,$7,$7,$8,$8)`,
			taskID, ch, op, mode, winner, finished, chAfter, opAfter); err != nil {
			t.Fatal(err)
		}
	}
	ip := func(v int) *int { return &v }

	duel(a, b, "ranked", &a, ip(1016), ip(984), at(1))
	duel(b, a, "ranked", &b, ip(1001), ip(999), at(3))
	duel(a, b, "friendly", &a, nil, nil, at(4))         // товарищеская — рейтинг не двигает
	duel(a, c, "ranked", &c, ip(980), ip(1019), at(10)) // после момента — не видна

	got, err := repo.RatingsAsOf(ctx, at(5))
	if err != nil {
		t.Fatal(err)
	}
	byUser := map[int64]int{}
	for _, e := range got {
		byUser[e.UserID] = e.Rating
	}
	if byUser[a] != 999 || byUser[b] != 1001 {
		t.Errorf("на 5-е: a=999, b=1001 (последняя дуэль 3-го), получили a=%d b=%d", byUser[a], byUser[b])
	}
	if _, ok := byUser[c]; ok {
		t.Error("c до момента не играл — в лестнице его быть не должно")
	}
}
