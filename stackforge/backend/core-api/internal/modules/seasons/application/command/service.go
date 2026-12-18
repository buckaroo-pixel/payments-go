// Package command — Sync: догнать сезоны и недельный снимок до момента now.
// Вызывается перед чтением (ленивое закрытие, как у истёкших дуэлей), поэтому
// идемпотентен и безопасен при гонке.
package command

import (
	"context"
	"fmt"
	"time"

	seasonsport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/seasons/application/port"
	seasonsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/seasons/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
)

type Service struct {
	repo   seasonsport.Repository
	tx     db.Transactor
	ladder seasonsport.LadderReader
	elo    seasonsport.EloLadderReader
}

func NewService(repo seasonsport.Repository, tx db.Transactor, ladder seasonsport.LadderReader, elo seasonsport.EloLadderReader) *Service {
	return &Service{repo: repo, tx: tx, ladder: ladder, elo: elo}
}

// Sync: (1) заводит сезоны от последнего известного до текущего месяца
// (пропущенные месяцы тоже — их итоги считаются "как было" на границу, а
// не на момент чтения, поэтому позднее чтение ничего не искажает);
// (2) закрывает все прошедшие; (3) при необходимости пишет снимки обеих
// лестниц (очки додзё и Эло) на начало текущей недели.
func (s *Service) Sync(ctx context.Context, now time.Time) error {
	current := seasonsdomain.PeriodOf(now)

	latest, found, err := s.repo.LatestPeriod(ctx)
	if err != nil {
		return err
	}
	start := current
	if found {
		start = latest
	}
	for p := start; !p.Time().After(current.Time()); p = p.Next() {
		if err := s.repo.EnsureSeason(ctx, p); err != nil {
			return err
		}
	}

	open, err := s.repo.ListOpenBefore(ctx, current)
	if err != nil {
		return err
	}
	for _, season := range open {
		if err := s.closeSeason(ctx, season, now); err != nil {
			return err
		}
	}

	week := seasonsdomain.WeekStart(now)
	if err := s.ensureWeekSnapshot(ctx, seasonsdomain.LadderDojo, week, s.ladder.LadderAsOf); err != nil {
		return err
	}
	return s.ensureWeekSnapshot(ctx, seasonsdomain.LadderElo, week, s.elo.EloLadderAsOf)
}

func (s *Service) closeSeason(ctx context.Context, season seasonsdomain.Season, now time.Time) error {
	entries, err := s.ladder.LadderBetween(ctx, season.Period.Time(), season.Period.EndsAt())
	if err != nil {
		return fmt.Errorf("лестница на закрытие сезона %s: %w", season.Period.Time().Format("2006-01"), err)
	}
	standings := seasonsdomain.RankStandings(entries)
	var winner *int64
	if len(standings) > 0 {
		id := standings[0].UserID
		winner = &id
	}
	return s.tx.WithinTx(ctx, func(q db.Querier) error {
		_, err := s.repo.CloseSeason(ctx, q, season.ID, now, winner, standings)
		return err
	})
}

// ensureWeekSnapshot — места лестницы "как было" на понедельник 00:00 (а не
// на момент чтения — поэтому позднее первое чтение недели ничего не
// искажает). Пустая лестница не пишется: снимок попробуется снова.
func (s *Service) ensureWeekSnapshot(ctx context.Context, ladder seasonsdomain.Ladder, week time.Time, asOf func(context.Context, time.Time) ([]seasonsdomain.LadderEntry, error)) error {
	has, err := s.repo.HasSnapshot(ctx, ladder, week)
	if err != nil || has {
		return err
	}
	entries, err := asOf(ctx, week)
	if err != nil {
		return fmt.Errorf("лестница (%s) для недельного снимка: %w", ladder, err)
	}
	standings := seasonsdomain.RankStandings(entries)
	if len(standings) == 0 {
		return nil
	}
	return s.tx.WithinTx(ctx, func(q db.Querier) error {
		return s.repo.SaveSnapshot(ctx, q, ladder, week, standings)
	})
}
