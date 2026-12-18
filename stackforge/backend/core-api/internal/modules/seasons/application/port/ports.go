// Package port — интерфейсы application-слоя seasons.
package port

import (
	"context"
	"time"

	seasonsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/seasons/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
)

type Repository interface {
	// LatestPeriod — период последнего заведённого сезона; found=false, если
	// сезонов ещё не было вовсе.
	LatestPeriod(ctx context.Context) (p seasonsdomain.Period, found bool, err error)
	// EnsureSeason — идемпотентно заводит сезон периода (гонка двух
	// первых чтений безопасна: UNIQUE(period) + ON CONFLICT DO NOTHING).
	EnsureSeason(ctx context.Context, p seasonsdomain.Period) error
	ListOpenBefore(ctx context.Context, p seasonsdomain.Period) ([]seasonsdomain.Season, error)
	// CloseSeason — CAS closed_at IS NULL: false, если сезон уже закрыт
	// другим конкурентным вызовом (тогда итоги не пишутся повторно).
	CloseSeason(ctx context.Context, q db.Querier, seasonID int64, closedAt time.Time, winnerID *int64, standings []seasonsdomain.Standing) (bool, error)
	ListClosed(ctx context.Context, limit int) ([]seasonsdomain.Season, error)
	TopStandings(ctx context.Context, seasonID int64, limit int) ([]seasonsdomain.Standing, error)

	// ViewerStandings — строка пользователя в итогах переданных сезонов
	// (ключ — id сезона); сезона без его строки в карте нет.
	ViewerStandings(ctx context.Context, userID int64, seasonIDs []int64) (map[int64]seasonsdomain.Standing, error)
	// BestStanding — лучшее место пользователя по всем закрытым сезонам
	// (при равных местах — более свежий сезон); found=false, если он не
	// попадал в итоги ни одного сезона.
	BestStanding(ctx context.Context, userID int64) (period seasonsdomain.Period, place int, found bool, err error)

	// Недельные снимки мест — по лестнице (очки додзё или Эло).
	HasSnapshot(ctx context.Context, ladder seasonsdomain.Ladder, week time.Time) (bool, error)
	SaveSnapshot(ctx context.Context, q db.Querier, ladder seasonsdomain.Ladder, week time.Time, standings []seasonsdomain.Standing) error
	SnapshotPlaces(ctx context.Context, ladder seasonsdomain.Ladder, week time.Time) (map[int64]int, error)
}

// LadderReader — лестницы очков додзё из submissions: накопительная "как
// было" на момент (недельное движение) и заработанная внутри окна
// (сезон — очки за месяц, карьерный тотал и ранги сезоном не трогаются).
type LadderReader interface {
	LadderAsOf(ctx context.Context, cutoff time.Time) ([]seasonsdomain.LadderEntry, error)
	LadderBetween(ctx context.Context, from, to time.Time) ([]seasonsdomain.LadderEntry, error)
	// PointEventsBetween — те же задачи, что у LadderBetween, но поштучно,
	// с моментом первого прохождения: из них лестница сезона
	// восстанавливается на любой момент внутри окна (серия титула).
	PointEventsBetween(ctx context.Context, from, to time.Time) ([]seasonsdomain.PointEvent, error)
}

// EloLadderReader — лестница Эло дуэлей из duels: текущая и "как было" на
// момент (по снимкам рейтинга завершённых дуэлей). Points в LadderEntry —
// рейтинг; Solved не используется.
type EloLadderReader interface {
	EloLadder(ctx context.Context) ([]seasonsdomain.LadderEntry, error)
	EloLadderAsOf(ctx context.Context, cutoff time.Time) ([]seasonsdomain.LadderEntry, error)
}

type UserReader interface {
	Nicknames(ctx context.Context, ids []int64) (map[int64]string, error)
}
