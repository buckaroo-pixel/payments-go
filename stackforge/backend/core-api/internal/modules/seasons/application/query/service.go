// Package query — текущий сезон, прошлые сезоны и движение по лестнице.
package query

import (
	"context"
	"time"

	seasonsport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/seasons/application/port"
	seasonsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/seasons/domain"
)

const pastTopSize = 5

type Service struct {
	repo   seasonsport.Repository
	ladder seasonsport.LadderReader
	elo    seasonsport.EloLadderReader
	users  seasonsport.UserReader
}

func NewService(repo seasonsport.Repository, ladder seasonsport.LadderReader, elo seasonsport.EloLadderReader, users seasonsport.UserReader) *Service {
	return &Service{repo: repo, ladder: ladder, elo: elo, users: users}
}

type Current struct {
	Period   time.Time
	EndsAt   time.Time
	DaysLeft int
}

func (s *Service) Current(now time.Time) Current {
	p := seasonsdomain.PeriodOf(now)
	return Current{Period: p.Time(), EndsAt: p.EndsAt(), DaysLeft: p.DaysLeft(now)}
}

// Standings — текущая лестница сезона (очки за месяц на данный момент):
// топ, место запросившего, если он в ней есть, и держатель титула.
type Standings struct {
	Top []StandingView
	Me  *StandingView
	// Title — верх лестницы сезона и сколько суток подряд он им остаётся
	// (см. seasonsdomain.HoldTitle); nil, если в месяце ещё никто ничего не
	// заработал.
	Title *Title
}

type Title struct {
	Holder   StandingView
	HeldDays int
}

func (s *Service) CurrentStandings(ctx context.Context, now time.Time, viewerID int64, limit int) (Standings, error) {
	p := seasonsdomain.PeriodOf(now)
	// Одни и те же события дают и лестницу на сейчас, и её историю по
	// дням — лидер лестницы и держатель титула не могут разойтись.
	events, err := s.ladder.PointEventsBetween(ctx, p.Time(), now)
	if err != nil {
		return Standings{}, err
	}
	ranked := seasonsdomain.RankStandings(seasonsdomain.LadderUntil(events, p.EndsAt()))
	hold, held := seasonsdomain.HoldTitle(events, p, now)
	need := map[int64]bool{}
	if held {
		need[hold.UserID] = true
	}
	for i, st := range ranked {
		if i < limit || st.UserID == viewerID {
			need[st.UserID] = true
		}
	}
	ids := make([]int64, 0, len(need))
	for id := range need {
		ids = append(ids, id)
	}
	names, err := s.users.Nicknames(ctx, ids)
	if err != nil {
		return Standings{}, err
	}
	out := Standings{Top: []StandingView{}}
	for i, st := range ranked {
		v := StandingView{Place: st.Place, UserID: st.UserID, Nickname: names[st.UserID], Points: st.Points, Solved: st.Solved}
		if i < limit {
			out.Top = append(out.Top, v)
		}
		if st.UserID == viewerID {
			me := v
			out.Me = &me
		}
		if held && st.UserID == hold.UserID {
			out.Title = &Title{Holder: v, HeldDays: hold.Days}
		}
	}
	return out, nil
}

// Best — лучшее место запросившего по всем закрытым сезонам; nil, если он
// не попадал в итоги ни одного.
type Best struct {
	Period time.Time
	Place  int
}

func (s *Service) Best(ctx context.Context, viewerID int64) (*Best, error) {
	period, place, found, err := s.repo.BestStanding(ctx, viewerID)
	if err != nil || !found {
		return nil, err
	}
	return &Best{Period: period.Time(), Place: place}, nil
}

type StandingView struct {
	Place    int
	UserID   int64
	Nickname string
	Points   int
	Solved   int
}

type PastSeason struct {
	Period   time.Time
	ClosedAt time.Time
	Winner   *StandingView
	Top      []StandingView
	// Me — строка запросившего в итогах сезона; nil, если он в сезоне
	// ничего не заработал.
	Me *StandingView
}

// Past — закрытые сезоны, свежие сверху, с топ-5 итоговой таблицы и местом
// запросившего.
func (s *Service) Past(ctx context.Context, limit int, viewerID int64) ([]PastSeason, error) {
	seasons, err := s.repo.ListClosed(ctx, limit)
	if err != nil {
		return nil, err
	}
	seasonIDs := make([]int64, len(seasons))
	for i, season := range seasons {
		seasonIDs[i] = season.ID
	}
	mine, err := s.repo.ViewerStandings(ctx, viewerID, seasonIDs)
	if err != nil {
		return nil, err
	}
	viewerName := ""
	if len(mine) > 0 {
		names, err := s.users.Nicknames(ctx, []int64{viewerID})
		if err != nil {
			return nil, err
		}
		viewerName = names[viewerID]
	}
	out := make([]PastSeason, 0, len(seasons))
	for _, season := range seasons {
		top, err := s.repo.TopStandings(ctx, season.ID, pastTopSize)
		if err != nil {
			return nil, err
		}
		ids := make([]int64, len(top))
		for i, st := range top {
			ids[i] = st.UserID
		}
		names, err := s.users.Nicknames(ctx, ids)
		if err != nil {
			return nil, err
		}
		views := make([]StandingView, len(top))
		for i, st := range top {
			views[i] = StandingView{Place: st.Place, UserID: st.UserID, Nickname: names[st.UserID], Points: st.Points, Solved: st.Solved}
		}
		ps := PastSeason{Period: season.Period.Time(), Top: views}
		if season.ClosedAt != nil {
			ps.ClosedAt = *season.ClosedAt
		}
		if season.WinnerID != nil && len(views) > 0 && views[0].UserID == *season.WinnerID {
			w := views[0]
			ps.Winner = &w
		}
		if st, ok := mine[season.ID]; ok {
			ps.Me = &StandingView{Place: st.Place, UserID: st.UserID, Nickname: viewerName, Points: st.Points, Solved: st.Solved}
		}
		out = append(out, ps)
	}
	return out, nil
}

// Movements — сдвиг места по глобальной лестнице очков додзё за текущую
// неделю (положительное — поднялся) относительно снимка на понедельник. Нет
// записи — участник не был в снимке, стрелки у него нет.
func (s *Service) Movements(ctx context.Context, now time.Time) (map[int64]int, error) {
	return s.movements(ctx, seasonsdomain.LadderDojo, now, s.ladder.LadderAsOf)
}

// EloMovements — то же для лестницы Эло дуэлей: текущие места против
// снимка рейтинга на понедельник.
func (s *Service) EloMovements(ctx context.Context, now time.Time) (map[int64]int, error) {
	return s.movements(ctx, seasonsdomain.LadderElo, now, func(ctx context.Context, _ time.Time) ([]seasonsdomain.LadderEntry, error) {
		return s.elo.EloLadder(ctx)
	})
}

func (s *Service) movements(ctx context.Context, ladder seasonsdomain.Ladder, now time.Time, current func(context.Context, time.Time) ([]seasonsdomain.LadderEntry, error)) (map[int64]int, error) {
	snapshot, err := s.repo.SnapshotPlaces(ctx, ladder, seasonsdomain.WeekStart(now))
	if err != nil {
		return nil, err
	}
	if len(snapshot) == 0 {
		return map[int64]int{}, nil
	}
	entries, err := current(ctx, now)
	if err != nil {
		return nil, err
	}
	out := make(map[int64]int, len(entries))
	for _, st := range seasonsdomain.RankStandings(entries) {
		if delta, ok := seasonsdomain.Movement(snapshot, st.UserID, st.Place); ok {
			out[st.UserID] = delta
		}
	}
	return out, nil
}
