package command

import (
	"context"
	"sort"
	"testing"
	"time"

	seasonsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/seasons/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
)

type fakeTx struct{}

func (fakeTx) WithinTx(_ context.Context, fn func(db.Querier) error) error { return fn(nil) }

type memRepo struct {
	seasons   map[time.Time]*seasonsdomain.Season
	nextID    int64
	standings map[int64][]seasonsdomain.Standing
	snapshots map[snapKey][]seasonsdomain.Standing
}

type snapKey struct {
	ladder seasonsdomain.Ladder
	week   time.Time
}

func newMemRepo() *memRepo {
	return &memRepo{seasons: map[time.Time]*seasonsdomain.Season{}, standings: map[int64][]seasonsdomain.Standing{}, snapshots: map[snapKey][]seasonsdomain.Standing{}}
}

func (m *memRepo) LatestPeriod(context.Context) (seasonsdomain.Period, bool, error) {
	var latest time.Time
	for p := range m.seasons {
		if p.After(latest) {
			latest = p
		}
	}
	if latest.IsZero() {
		return seasonsdomain.Period{}, false, nil
	}
	return seasonsdomain.PeriodOf(latest), true, nil
}
func (m *memRepo) EnsureSeason(_ context.Context, p seasonsdomain.Period) error {
	if _, ok := m.seasons[p.Time()]; !ok {
		m.nextID++
		m.seasons[p.Time()] = &seasonsdomain.Season{ID: m.nextID, Period: p}
	}
	return nil
}
func (m *memRepo) ListOpenBefore(_ context.Context, p seasonsdomain.Period) ([]seasonsdomain.Season, error) {
	var out []seasonsdomain.Season
	for t, s := range m.seasons {
		if s.ClosedAt == nil && t.Before(p.Time()) {
			out = append(out, *s)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Period.Time().Before(out[j].Period.Time()) })
	return out, nil
}
func (m *memRepo) CloseSeason(_ context.Context, _ db.Querier, id int64, at time.Time, winner *int64, st []seasonsdomain.Standing) (bool, error) {
	for _, s := range m.seasons {
		if s.ID == id {
			if s.ClosedAt != nil {
				return false, nil
			}
			s.ClosedAt, s.WinnerID = &at, winner
			m.standings[id] = st
			return true, nil
		}
	}
	return false, nil
}
func (m *memRepo) ListClosed(context.Context, int) ([]seasonsdomain.Season, error) { return nil, nil }
func (m *memRepo) TopStandings(context.Context, int64, int) ([]seasonsdomain.Standing, error) {
	return nil, nil
}
func (m *memRepo) ViewerStandings(context.Context, int64, []int64) (map[int64]seasonsdomain.Standing, error) {
	return nil, nil
}
func (m *memRepo) BestStanding(context.Context, int64) (seasonsdomain.Period, int, bool, error) {
	return seasonsdomain.Period{}, 0, false, nil
}
func (m *memRepo) HasSnapshot(_ context.Context, l seasonsdomain.Ladder, w time.Time) (bool, error) {
	_, ok := m.snapshots[snapKey{l, w}]
	return ok, nil
}
func (m *memRepo) SaveSnapshot(_ context.Context, _ db.Querier, l seasonsdomain.Ladder, w time.Time, st []seasonsdomain.Standing) error {
	m.snapshots[snapKey{l, w}] = st
	return nil
}
func (m *memRepo) SnapshotPlaces(context.Context, seasonsdomain.Ladder, time.Time) (map[int64]int, error) {
	return nil, nil
}

// fakeLadder отдаёт разную лестницу в зависимости от момента: проверяем,
// что итоги сезона берутся на его границу, а не на момент чтения.
type fakeLadder struct {
	calls   []time.Time
	windows []time.Time
}

func (f *fakeLadder) LadderAsOf(_ context.Context, cutoff time.Time) ([]seasonsdomain.LadderEntry, error) {
	f.calls = append(f.calls, cutoff)
	return []seasonsdomain.LadderEntry{{UserID: 1, Points: 500}, {UserID: 2, Points: 90}}, nil
}

// LadderBetween — очки, заработанные именно в окне: в августе побеждает
// user 2, в сентябре user 1, хотя карьерный тотал user 1 всё время больше.
func (f *fakeLadder) LadderBetween(_ context.Context, from, _ time.Time) ([]seasonsdomain.LadderEntry, error) {
	f.windows = append(f.windows, from)
	if from.Month() == time.August {
		return []seasonsdomain.LadderEntry{{UserID: 1, Points: 5}, {UserID: 2, Points: 30}}, nil
	}
	return []seasonsdomain.LadderEntry{{UserID: 1, Points: 40}, {UserID: 2, Points: 10}}, nil
}

func (f *fakeLadder) PointEventsBetween(context.Context, time.Time, time.Time) ([]seasonsdomain.PointEvent, error) {
	return nil, nil
}

// fakeElo — рейтинг "как было": на понедельник впереди user 2, сейчас — user 1.
type fakeElo struct{ calls []time.Time }

func (f *fakeElo) EloLadder(context.Context) ([]seasonsdomain.LadderEntry, error) {
	return []seasonsdomain.LadderEntry{{UserID: 1, Points: 1100}, {UserID: 2, Points: 1050}}, nil
}
func (f *fakeElo) EloLadderAsOf(_ context.Context, cutoff time.Time) ([]seasonsdomain.LadderEntry, error) {
	f.calls = append(f.calls, cutoff)
	return []seasonsdomain.LadderEntry{{UserID: 1, Points: 1000}, {UserID: 2, Points: 1030}}, nil
}

func date(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 12, 0, 0, 0, time.UTC) }

func TestSyncFirstRunCreatesOnlyCurrentSeason(t *testing.T) {
	repo := newMemRepo()
	s := NewService(repo, fakeTx{}, &fakeLadder{}, &fakeElo{})
	if err := s.Sync(context.Background(), date(2026, time.September, 10)); err != nil {
		t.Fatal(err)
	}
	if len(repo.seasons) != 1 {
		t.Fatalf("на первом запуске заводится только текущий сезон, а не история: %d", len(repo.seasons))
	}
}

func TestSyncClosesElapsedSeasonsAtTheirBoundary(t *testing.T) {
	repo := newMemRepo()
	ladder := &fakeLadder{}
	s := NewService(repo, fakeTx{}, ladder, &fakeElo{})
	ctx := context.Background()
	_ = s.Sync(ctx, date(2026, time.August, 15)) // заводит август

	// Читаем только 20 октября: пропущены и сентябрь, и часть октября.
	if err := s.Sync(ctx, date(2026, time.October, 20)); err != nil {
		t.Fatal(err)
	}
	aug := repo.seasons[time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC)]
	sep := repo.seasons[time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)]
	oct := repo.seasons[time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)]
	if aug.ClosedAt == nil || sep.ClosedAt == nil || oct == nil || oct.ClosedAt != nil {
		t.Fatalf("август и сентябрь закрыты, октябрь открыт: %+v %+v %+v", aug, sep, oct)
	}
	if *aug.WinnerID != 2 {
		t.Errorf("по очкам, заработанным в августе, впереди user 2 (30 > 5), получили %d", *aug.WinnerID)
	}
	if *sep.WinnerID != 1 {
		t.Errorf("по очкам, заработанным в сентябре, впереди user 1 (40 > 10), получили %d", *sep.WinnerID)
	}
}

func TestSyncIsIdempotent(t *testing.T) {
	repo := newMemRepo()
	ladder := &fakeLadder{}
	s := NewService(repo, fakeTx{}, ladder, &fakeElo{})
	ctx := context.Background()
	_ = s.Sync(ctx, date(2026, time.August, 15))
	_ = s.Sync(ctx, date(2026, time.September, 5))
	closedAt := *repo.seasons[time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC)].ClosedAt
	calls := len(ladder.calls)
	if err := s.Sync(ctx, date(2026, time.September, 6)); err != nil {
		t.Fatal(err)
	}
	if !repo.seasons[time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC)].ClosedAt.Equal(closedAt) {
		t.Error("повторный Sync не должен перезакрывать сезон")
	}
	if len(ladder.calls) != calls {
		t.Errorf("повторный Sync в ту же неделю не должен пересчитывать лестницу: было %d вызовов, стало %d", calls, len(ladder.calls))
	}
}

func TestSyncWritesWeekSnapshotAtWeekStart(t *testing.T) {
	repo := newMemRepo()
	ladder := &fakeLadder{}
	s := NewService(repo, fakeTx{}, ladder, &fakeElo{})
	now := date(2026, time.September, 24) // четверг
	if err := s.Sync(context.Background(), now); err != nil {
		t.Fatal(err)
	}
	monday := time.Date(2026, 9, 21, 0, 0, 0, 0, time.UTC)
	if len(repo.snapshots[snapKey{seasonsdomain.LadderDojo, monday}]) == 0 {
		t.Fatal("снимок недели должен лежать на понедельник, а не на момент чтения")
	}
	if !ladder.calls[len(ladder.calls)-1].Equal(monday) {
		t.Errorf("лестница для снимка считается на понедельник 00:00, получили %v", ladder.calls)
	}
}

// Лестница Эло снимается тем же механизмом, на тот же понедельник, отдельно
// от очков додзё: места у двух лестниц свои.
func TestSyncWritesEloSnapshotSeparately(t *testing.T) {
	repo := newMemRepo()
	elo := &fakeElo{}
	s := NewService(repo, fakeTx{}, &fakeLadder{}, elo)
	now := date(2026, time.September, 24)
	if err := s.Sync(context.Background(), now); err != nil {
		t.Fatal(err)
	}
	monday := time.Date(2026, 9, 21, 0, 0, 0, 0, time.UTC)
	got := repo.snapshots[snapKey{seasonsdomain.LadderElo, monday}]
	if len(got) != 2 || got[0].UserID != 2 || got[0].Place != 1 {
		t.Fatalf("снимок Эло на понедельник: впереди user 2 (1030 > 1000), получили %+v", got)
	}
	if len(elo.calls) != 1 || !elo.calls[0].Equal(monday) {
		t.Fatalf("рейтинг для снимка берётся на понедельник 00:00: %v", elo.calls)
	}
	if err := s.Sync(context.Background(), now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if len(elo.calls) != 1 {
		t.Errorf("повторный Sync в ту же неделю не пересчитывает снимок Эло: %d вызовов", len(elo.calls))
	}
}
