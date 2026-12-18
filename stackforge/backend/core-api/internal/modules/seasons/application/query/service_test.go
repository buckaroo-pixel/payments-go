package query

import (
	"context"
	"testing"
	"time"

	seasonsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/seasons/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
)

type fakeRepo struct {
	closed    []seasonsdomain.Season
	top       map[int64][]seasonsdomain.Standing
	mine      map[int64]seasonsdomain.Standing
	snapshots map[seasonsdomain.Ladder]map[int64]int
}

func (f *fakeRepo) LatestPeriod(context.Context) (seasonsdomain.Period, bool, error) {
	return seasonsdomain.Period{}, false, nil
}
func (f *fakeRepo) EnsureSeason(context.Context, seasonsdomain.Period) error { return nil }
func (f *fakeRepo) ListOpenBefore(context.Context, seasonsdomain.Period) ([]seasonsdomain.Season, error) {
	return nil, nil
}
func (f *fakeRepo) CloseSeason(context.Context, db.Querier, int64, time.Time, *int64, []seasonsdomain.Standing) (bool, error) {
	return false, nil
}
func (f *fakeRepo) ListClosed(context.Context, int) ([]seasonsdomain.Season, error) {
	return f.closed, nil
}
func (f *fakeRepo) TopStandings(_ context.Context, id int64, _ int) ([]seasonsdomain.Standing, error) {
	return f.top[id], nil
}
func (f *fakeRepo) ViewerStandings(context.Context, int64, []int64) (map[int64]seasonsdomain.Standing, error) {
	return f.mine, nil
}
func (f *fakeRepo) BestStanding(context.Context, int64) (seasonsdomain.Period, int, bool, error) {
	return seasonsdomain.Period{}, 0, false, nil
}
func (f *fakeRepo) HasSnapshot(context.Context, seasonsdomain.Ladder, time.Time) (bool, error) {
	return true, nil
}
func (f *fakeRepo) SaveSnapshot(context.Context, db.Querier, seasonsdomain.Ladder, time.Time, []seasonsdomain.Standing) error {
	return nil
}
func (f *fakeRepo) SnapshotPlaces(_ context.Context, l seasonsdomain.Ladder, _ time.Time) (map[int64]int, error) {
	return f.snapshots[l], nil
}

type fakeLadder struct{ events []seasonsdomain.PointEvent }

func (f *fakeLadder) LadderAsOf(context.Context, time.Time) ([]seasonsdomain.LadderEntry, error) {
	return []seasonsdomain.LadderEntry{{UserID: 1, Points: 100}, {UserID: 2, Points: 50}}, nil
}
func (f *fakeLadder) LadderBetween(context.Context, time.Time, time.Time) ([]seasonsdomain.LadderEntry, error) {
	return nil, nil
}
func (f *fakeLadder) PointEventsBetween(context.Context, time.Time, time.Time) ([]seasonsdomain.PointEvent, error) {
	return f.events, nil
}

type fakeElo struct{}

func (fakeElo) EloLadder(context.Context) ([]seasonsdomain.LadderEntry, error) {
	return []seasonsdomain.LadderEntry{{UserID: 1, Points: 1100}, {UserID: 2, Points: 1200}, {UserID: 3, Points: 900}}, nil
}
func (fakeElo) EloLadderAsOf(context.Context, time.Time) ([]seasonsdomain.LadderEntry, error) {
	return nil, nil
}

type fakeUsers struct{}

func (fakeUsers) Nicknames(_ context.Context, ids []int64) (map[int64]string, error) {
	names := map[int64]string{1: "taka_no_me", 2: "shinobi_ops", 3: "kuro_hako"}
	out := map[int64]string{}
	for _, id := range ids {
		out[id] = names[id]
	}
	return out, nil
}

func at(day, hour int) time.Time {
	return time.Date(2026, time.September, day, hour, 0, 0, 0, time.UTC)
}

// Держатель титула — тот же, кто первый в лестнице сезона, с серией по дням.
func TestCurrentStandingsTitle(t *testing.T) {
	ladder := &fakeLadder{events: []seasonsdomain.PointEvent{
		{UserID: 2, At: at(2, 9), Points: 10},
		{UserID: 1, At: at(5, 9), Points: 20},
	}}
	s := NewService(&fakeRepo{}, ladder, fakeElo{}, fakeUsers{})
	st, err := s.CurrentStandings(context.Background(), at(8, 12), 2, 5)
	if err != nil {
		t.Fatal(err)
	}
	if st.Title == nil || st.Title.Holder.UserID != st.Top[0].UserID || st.Title.Holder.Nickname != "taka_no_me" {
		t.Fatalf("сёгун — верх лестницы сезона: %+v, top=%+v", st.Title, st.Top)
	}
	if st.Title.HeldDays != 4 {
		t.Errorf("5, 6, 7 и 8 сентября — 4 дня, получили %d", st.Title.HeldDays)
	}
	if st.Me == nil || st.Me.Place != 2 {
		t.Errorf("запросивший на 2 месте: %+v", st.Me)
	}
}

func TestCurrentStandingsEmptySeasonHasNoTitle(t *testing.T) {
	s := NewService(&fakeRepo{}, &fakeLadder{}, fakeElo{}, fakeUsers{})
	st, err := s.CurrentStandings(context.Background(), at(8, 12), 2, 5)
	if err != nil {
		t.Fatal(err)
	}
	if st.Title != nil || len(st.Top) != 0 || st.Top == nil {
		t.Fatalf("пустой сезон: без титула, топ — пустой срез, не nil: %+v", st)
	}
}

// Место запросившего в прошлых сезонах — своя строка итогов, а где его
// не было — nil (на экране "—").
func TestPastCarriesViewerPlace(t *testing.T) {
	winner := int64(1)
	aug := seasonsdomain.PeriodOf(time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC))
	jul := seasonsdomain.PeriodOf(time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC))
	closedAt := time.Now()
	repo := &fakeRepo{
		closed: []seasonsdomain.Season{
			{ID: 10, Period: aug, ClosedAt: &closedAt, WinnerID: &winner},
			{ID: 9, Period: jul, ClosedAt: &closedAt, WinnerID: &winner},
		},
		top: map[int64][]seasonsdomain.Standing{
			10: {{UserID: 1, Place: 1, Points: 50}},
			9:  {{UserID: 1, Place: 1, Points: 40}},
		},
		mine: map[int64]seasonsdomain.Standing{10: {UserID: 3, Place: 6, Points: 12}},
	}
	s := NewService(repo, &fakeLadder{}, fakeElo{}, fakeUsers{})
	past, err := s.Past(context.Background(), 12, 3)
	if err != nil {
		t.Fatal(err)
	}
	if past[0].Me == nil || past[0].Me.Place != 6 || past[0].Me.Nickname != "kuro_hako" {
		t.Errorf("в августе запросивший 6-й: %+v", past[0].Me)
	}
	if past[1].Me != nil {
		t.Errorf("в июле строки нет: %+v", past[1].Me)
	}
	if past[0].Winner == nil || past[0].Winner.Nickname != "taka_no_me" {
		t.Errorf("сёгун сезона: %+v", past[0].Winner)
	}
}

// Движение по Эло — текущие места (рейтинг по убыванию) против снимка
// понедельника; кого не было в снимке — без записи.
func TestEloMovements(t *testing.T) {
	repo := &fakeRepo{snapshots: map[seasonsdomain.Ladder]map[int64]int{
		seasonsdomain.LadderElo:  {1: 1, 2: 2},
		seasonsdomain.LadderDojo: {1: 2, 2: 1},
	}}
	s := NewService(repo, &fakeLadder{}, fakeElo{}, fakeUsers{})
	got, err := s.EloMovements(context.Background(), at(24, 10))
	if err != nil {
		t.Fatal(err)
	}
	if got[2] != 1 || got[1] != -1 {
		t.Errorf("user 2 поднялся на 1, user 1 опустился на 1: %v", got)
	}
	if _, ok := got[3]; ok {
		t.Error("user 3 не было в снимке — стрелки нет")
	}
	dojo, _ := s.Movements(context.Background(), at(24, 10))
	if dojo[1] != 1 || dojo[2] != -1 {
		t.Errorf("очки додзё читают свой снимок: %v", dojo)
	}
}
