// Package query — операции duels, которые читают: Get/ListMine/Rating.
// Get/ListMine попутно переводят просроченные дуэли в expired прямо на
// чтении (см. duelsdomain.Duel.Expire/ResolveExpiry) — единственное
// отклонение от чистого CQRS в этом кодовой базе: отдельный тикер/reaper
// для этого избыточен, дуэль не держит реальных ресурсов, только строку в
// БД, и снаружи Get/ListMine всё равно остаются чистыми запросами
// (сигнатура и результат не меняются от того, что попутно погасили
// протухшую запись). Раньше это была просто перестановка статуса; с
// Волны 2 (Блок 1) разрешение активной гонки определяет победителя по
// счёту тестов и считает рейтинг — полноценный переход состояния, поэтому
// сама запись идёт через repo.ResolveActiveDuel (атомарный CAS по
// status='active'), не через обычный Save: оба участника опрашивают
// комнату каждые 4с, и рано или поздно два запроса увидят одно и то же
// истёкшее время одновременно — тут нельзя допустить двойное применение
// рейтинга.
package query

import (
	"context"
	"errors"
	"time"

	duelsport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/duels/application/port"
	duelsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/duels/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
)

// defaultRating — Эло новичка, до первой рейтинговой дуэли.
const defaultRating = 1000

type Service struct {
	repo duelsport.Repository
	tx   db.Transactor
	// progress — счёт последней/лучшей сдачи участника в конкретной дуэли
	// (см. duelsport.ProgressReader). nil у "раннего" экземпляра
	// (composition.go, duelsmodule.NewQuery) — тот нужен только для
	// FindActiveDuelID и никогда не доходит до expireIfNeeded с активной
	// гонкой, поэтому нулевой прогресс-ридер там безопасен.
	progress duelsport.ProgressReader
	// publisher — duels.Finished при разрешении истёкшей гонки (см. Волна 2,
	// Блок 5) — источник строки "дуэль сыграна" в ленте активности.
	publisher duelsport.EventPublisher
}

func NewService(repo duelsport.Repository, tx db.Transactor, progress duelsport.ProgressReader, publisher duelsport.EventPublisher) *Service {
	return &Service{repo: repo, tx: tx, progress: progress, publisher: publisher}
}

func (s *Service) Get(ctx context.Context, id int64) (*duelsdomain.Duel, error) {
	d, err := s.repo.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if d == nil {
		return nil, apperr.NotFound("дуэль не найдена")
	}
	if err := s.expireIfNeeded(ctx, d); err != nil {
		return nil, err
	}
	return d, nil
}

func (s *Service) Rematch(ctx context.Context, duelID int64) (*duelsdomain.Duel, error) {
	return s.repo.FindRematchBySource(ctx, duelID)
}

func (s *Service) Presence(ctx context.Context, duelID int64) (map[int64]duelsport.Presence, error) {
	return s.repo.Presence(ctx, duelID)
}

// ListMine — приглашения, активные дуэли и история пользователя, свежие
// сверху.
func (s *Service) ListMine(ctx context.Context, userID int64, limit int, cursor int64) ([]*duelsdomain.Duel, int, error) {
	list, total, err := s.repo.ListByParticipant(ctx, userID, limit, cursor)
	if err != nil {
		return nil, 0, err
	}
	for _, d := range list {
		if err := s.expireIfNeeded(ctx, d); err != nil {
			return nil, 0, err
		}
	}
	return list, total, nil
}

// Rating — текущий дан/Эло пользователя; defaultRating, если рейтинговых
// дуэлей ещё не было (без записи строки впрок).
func (s *Service) Rating(ctx context.Context, userID int64) (int, error) {
	rating, err := s.repo.FindRating(ctx, userID)
	if err != nil {
		return 0, err
	}
	if rating == nil {
		return defaultRating, nil
	}
	return *rating, nil
}

// WinsLosses — счётчик одного пользователя (карточка ранга на Главной,
// см. profileport.DuelRatingReader) — тонкая обёртка над WinsLossesBatch,
// без нового обхода схемы: тот же запрос, что уже строит лидерборд, просто
// с одним id.
func (s *Service) WinsLosses(ctx context.Context, userID int64) (wins int, losses int, err error) {
	m, err := s.repo.WinsLossesBatch(ctx, []int64{userID})
	if err != nil {
		return 0, 0, err
	}
	wl := m[userID]
	return wl.Wins, wl.Losses, nil
}

// FindActiveDuelID — есть ли у пользователя активная дуэль по этой задаче
// прямо сейчас; nil, если нет. Единственный потребитель — submissions (см.
// composition/bridge, ActiveDuelFinder): каждая сдача по задаче во время
// гонки помечается duel_id ещё на создании, чтобы полоса прогресса
// соперника видела и неудачные попытки, не только выигрышную.
func (s *Service) FindActiveDuelID(ctx context.Context, userID, taskID int64) (*int64, error) {
	d, err := s.repo.FindActiveByParticipantAndTask(ctx, userID, taskID)
	if err != nil {
		return nil, err
	}
	if d == nil {
		return nil, nil
	}
	id := d.ID()
	return &id, nil
}

// ListRatings — лестница Эло целиком (или сужена до userIDs), по убыванию
// рейтинга (недельное движение, seasons).
func (s *Service) ListRatings(ctx context.Context, userIDs []int64) ([]duelsport.RatingEntry, error) {
	return s.repo.ListRatings(ctx, userIDs)
}

// RatingsPage — лидерборд Эло: верх, число участников и строка зрителя с
// местом — см. application/port.
func (s *Service) RatingsPage(ctx context.Context, userIDs []int64, viewerID int64, limit int) (duelsport.RatingsPage, error) {
	return s.repo.RatingsPage(ctx, userIDs, viewerID, limit)
}

// RatingsAsOf — см. package doc в application/port (недельный снимок
// лестницы Эло).
func (s *Service) RatingsAsOf(ctx context.Context, cutoff time.Time) ([]duelsport.RatingEntry, error) {
	return s.repo.RatingsAsOf(ctx, cutoff)
}

// WinsLossesBatch — см. package doc в application/port.
func (s *Service) WinsLossesBatch(ctx context.Context, userIDs []int64) (map[int64]duelsport.WinsLosses, error) {
	return s.repo.WinsLossesBatch(ctx, userIDs)
}

// RatingSnapshot — тонкая обёртка над repo.FindRatingSnapshot (см. package
// doc в application/port): before/after обеих сторон уже завершённой
// рейтинговой дуэли, для отдачи наружу вместе с комнатой (см. duelshttp,
// roomView) — фронт показывает "1502 → 1516" вместо голого предсказания.
func (s *Service) RatingSnapshot(ctx context.Context, duelID int64) (chBefore, chAfter, opBefore, opAfter *int, err error) {
	return s.repo.FindRatingSnapshot(ctx, duelID)
}

// RatingDeltas — изменение рейтинга userID по набору дуэлей (см. package
// doc в application/port): список «мои дуэли» показывает «+14»/«−9» у
// рейтинговых итогов без запроса на каждую строку.
func (s *Service) RatingDeltas(ctx context.Context, duelIDs []int64, userID int64) (map[int64]int, error) {
	return s.repo.RatingDeltas(ctx, duelIDs, userID)
}

// expireIfNeeded — переводит просроченный вызов/гонку в expired прямо на
// чтении — отдельный фоновый reaper для этого избыточен: дуэль не держит
// реальных ресурсов, в отличие от песочницы, только строку в БД.
// Приглашение (pending) гасит d.Expire — там нечего разрешать, кроме
// статуса. Активная гонка мимо истёкшего дедлайна требует полноценного
// разрешения (победитель по счёту тестов, рейтинг) — см. resolveExpiredRace.
func (s *Service) expireIfNeeded(ctx context.Context, d *duelsdomain.Duel) error {
	now := time.Now()
	if d.Expire(now) {
		err := s.tx.WithinTx(ctx, func(q db.Querier) error {
			return s.repo.Save(ctx, q, d)
		})
		if !errors.Is(err, duelsport.ErrNotPending) {
			return err
		}
		// Вызов успели принять/погасить параллельно — показываем свежий.
		fresh, err := s.repo.FindByID(ctx, d.ID())
		if err != nil {
			return err
		}
		if fresh != nil {
			*d = *fresh
		}
		return nil
	}
	return s.resolveExpiredRace(ctx, d, now)
}

// resolveExpiredRace — разрешение активной гонки, истёкшей по времени:
// победитель определяется счётом пройденных тестов (nil — настоящая ничья,
// см. determineWinnerByProgress), рейтинг считается только для ranked.
// Запись — через ResolveActiveDuel: атомарный CAS по status='active', та же
// защита от двойного применения, что и у обычной победы (см.
// application/command, resolveWithWinner) — здесь особенно важна, потому что
// срабатывает от ПОЛЛИНГА: оба участника опрашивают комнату каждые 4с, и
// рано или поздно два запроса увидят один и тот же истёкший дедлайн
// одновременно. ok=false — кто-то уже разрешил дуэль между нашей проверкой
// статуса и записью; тогда перечитываем свежую запись вместо повторного
// начисления рейтинга.
func (s *Service) resolveExpiredRace(ctx context.Context, d *duelsdomain.Duel, now time.Time) error {
	if !d.PastRaceDeadline(now) {
		return nil
	}
	winnerID, err := s.determineWinnerByProgress(ctx, d)
	if err != nil {
		return err
	}

	var resolved bool
	if err := s.tx.WithinTx(ctx, func(q db.Querier) error {
		reason := duelsdomain.FinishReasonTimeout
		outcome := duelsport.ResolveOutcome{WinnerID: winnerID, FinishedAt: now, FinishReason: &reason}
		var eloDelta *int
		if winnerID != nil && d.Mode() == duelsdomain.ModeRanked {
			loserID := d.ChallengerID()
			if *winnerID == loserID {
				loserID = d.OpponentID()
			}
			// Под блокировкой рейтингов, в одной транзакции с записью — см.
			// duelsport.Repository.LockRatings.
			ratings, err := s.repo.LockRatings(ctx, q, *winnerID, loserID)
			if err != nil {
				return err
			}
			delta := outcome.ApplyElo(d.ChallengerID(), *winnerID,
				duelsport.RatingOr(ratings, *winnerID, defaultRating), duelsport.RatingOr(ratings, loserID, defaultRating))
			eloDelta = &delta
		}
		ok, err := s.repo.ResolveActiveDuel(ctx, q, d.ID(), d.ChallengerID(), d.OpponentID(), duelsdomain.StatusExpired, outcome)
		if err != nil || !ok {
			return err
		}
		resolved = true
		return s.publisher.Publish(ctx, q, duelsdomain.Finished{
			DuelID: d.ID(), ChallengerID: d.ChallengerID(), OpponentID: d.OpponentID(),
			WinnerID: winnerID, Mode: d.Mode(), EloDelta: eloDelta,
		})
	}); err != nil {
		return err
	}

	if !resolved {
		fresh, err := s.repo.FindByID(ctx, d.ID())
		if err != nil {
			return err
		}
		if fresh != nil {
			*d = *fresh
		}
		return nil
	}
	d.ResolveExpiry(now, winnerID)
	return nil
}

// determineWinnerByProgress — победитель по лучшему счёту пройденных тестов
// среди сдач, привязанных к дуэли (см. duelsport.ProgressReader). nil —
// настоящая ничья: либо счёт равный (включая 0:0 у обоих, если found=false
// трактуется как 0 пройденных), либо никто не сдал ни одного теста — домен
// эти два случая не различает, различает только подпись на фронте по тем же
// счётчикам.
func (s *Service) determineWinnerByProgress(ctx context.Context, d *duelsdomain.Duel) (*int64, error) {
	challengerPassed, _, _, err := s.progress.LatestDuelProgress(ctx, d.ID(), d.ChallengerID())
	if err != nil {
		return nil, err
	}
	opponentPassed, _, _, err := s.progress.LatestDuelProgress(ctx, d.ID(), d.OpponentID())
	if err != nil {
		return nil, err
	}
	switch {
	case challengerPassed > opponentPassed:
		id := d.ChallengerID()
		return &id, nil
	case opponentPassed > challengerPassed:
		id := d.OpponentID()
		return &id, nil
	default:
		return nil, nil
	}
}
