package postgres

import (
	"context"
	"fmt"
	"testing"
	"time"

	seasonsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/seasons/domain"
)

// Место запросившего в прошлых сезонах и лучший результат читаются только
// из закрытых сезонов; при равных местах лучший — более свежий.
func TestViewerStandingsAndBest(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	r := NewRepository(pool)
	tag := time.Now().UnixNano()

	newUser := func(name string) int64 {
		var id int64
		if err := pool.QueryRow(ctx, `INSERT INTO core.users (email, password_hash) VALUES ($1,'x') RETURNING id`,
			fmt.Sprintf("%s%d@season.test", name, tag)).Scan(&id); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM core.users WHERE id = $1`, id) })
		return id
	}
	viewer, other := newUser("viewer"), newUser("other")
	if _, _, found, err := r.BestStanding(ctx, viewer); err != nil || found {
		t.Fatalf("без итогов лучшего результата нет: found=%v err=%v", found, err)
	}

	closeWith := func(month time.Month, standings []seasonsdomain.Standing) int64 {
		p := seasonsdomain.PeriodOf(time.Date(2002, month, 1, 0, 0, 0, 0, time.UTC))
		pool.Exec(ctx, `DELETE FROM core.seasons WHERE period = $1`, p.Time())
		t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM core.seasons WHERE period = $1`, p.Time()) })
		if err := r.EnsureSeason(ctx, p); err != nil {
			t.Fatal(err)
		}
		var id int64
		if err := pool.QueryRow(ctx, `SELECT id FROM core.seasons WHERE period = $1`, p.Time()).Scan(&id); err != nil {
			t.Fatal(err)
		}
		if ok, err := r.CloseSeason(ctx, pool, id, time.Now(), &standings[0].UserID, standings); err != nil || !ok {
			t.Fatalf("закрытие: ok=%v err=%v", ok, err)
		}
		return id
	}
	june := closeWith(time.June, []seasonsdomain.Standing{{UserID: viewer, Place: 1, Points: 30}, {UserID: other, Place: 2, Points: 20}})
	july := closeWith(time.July, []seasonsdomain.Standing{{UserID: other, Place: 1, Points: 50}})
	aug := closeWith(time.August, []seasonsdomain.Standing{{UserID: viewer, Place: 1, Points: 40}, {UserID: other, Place: 2, Points: 5}})

	mine, err := r.ViewerStandings(ctx, viewer, []int64{june, july, aug})
	if err != nil {
		t.Fatal(err)
	}
	if len(mine) != 2 || mine[june].Place != 1 || mine[aug].Points != 40 {
		t.Fatalf("строки запросившего — только в июне и августе: %+v", mine)
	}
	if _, ok := mine[july]; ok {
		t.Error("в июле запросивший ничего не заработал — строки нет")
	}

	period, place, found, err := r.BestStanding(ctx, viewer)
	if err != nil || !found || place != 1 || period.Time().Month() != time.August {
		t.Fatalf("лучший результат — 1 место, из двух равных — более свежий август: %v %d %v %v", period.Time(), place, found, err)
	}
	period, place, found, err = r.BestStanding(ctx, other)
	if err != nil || !found || place != 1 || period.Time().Month() != time.July {
		t.Fatalf("у второго лучший результат — 1 место в июле: %v %d %v %v", period.Time(), place, found, err)
	}
}

// Снимки двух лестниц на одну и ту же неделю не мешают друг другу: у
// каждой свои места.
func TestSnapshotsAreSeparatedByLadder(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	r := NewRepository(pool)

	var userID int64
	if err := pool.QueryRow(ctx, `INSERT INTO core.users (email, password_hash) VALUES ($1,'x') RETURNING id`,
		fmt.Sprintf("snap%d@season.test", time.Now().UnixNano())).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM core.users WHERE id = $1`, userID) })
	week := time.Date(2002, 3, 4, 0, 0, 0, 0, time.UTC)

	if err := r.SaveSnapshot(ctx, pool, seasonsdomain.LadderDojo, week, []seasonsdomain.Standing{{UserID: userID, Place: 3, Points: 40}}); err != nil {
		t.Fatal(err)
	}
	if has, err := r.HasSnapshot(ctx, seasonsdomain.LadderElo, week); err != nil || has {
		t.Fatalf("снимок очков додзё не должен считаться снимком Эло: has=%v err=%v", has, err)
	}
	if err := r.SaveSnapshot(ctx, pool, seasonsdomain.LadderElo, week, []seasonsdomain.Standing{{UserID: userID, Place: 7, Points: 1040}}); err != nil {
		t.Fatal(err)
	}
	dojo, _ := r.SnapshotPlaces(ctx, seasonsdomain.LadderDojo, week)
	elo, _ := r.SnapshotPlaces(ctx, seasonsdomain.LadderElo, week)
	if dojo[userID] != 3 || elo[userID] != 7 {
		t.Fatalf("места лестниц раздельны: dojo=%d elo=%d", dojo[userID], elo[userID])
	}
}
