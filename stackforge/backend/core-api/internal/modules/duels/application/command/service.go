// Package command — операции duels, которые мутируют состояние:
// Challenge/Accept/Decline/Cancel/HandleGradedSubmission.
package command

import (
	"context"
	"errors"
	"time"

	duelsport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/duels/application/port"
	duelsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/duels/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
)

// defaultRating — Эло новичка, до первой рейтинговой дуэли. Формула самой
// дельты — duelsdomain.EloDelta, один источник на весь модуль (раньше
// дублировалась бы между этим файлом и application/query).
const defaultRating = 1000

// Service — зависит от узких read-портов на tasks (задача существует) и
// users (соперник существует). submissions в зависимостях нет: гонку duels
// узнаёт через событие submissions.Graded (см. HandleGradedSubmission),
// которое подписывает adapters/in/consumer, а не через прямой вызов.
type Service struct {
	repo      duelsport.Repository
	tx        db.Transactor
	publisher duelsport.EventPublisher
	tasks     duelsport.TaskReader
	users     duelsport.UserReader
}

func NewService(repo duelsport.Repository, tx db.Transactor, publisher duelsport.EventPublisher, tasksReader duelsport.TaskReader, usersReader duelsport.UserReader) *Service {
	return &Service{repo: repo, tx: tx, publisher: publisher, tasks: tasksReader, users: usersReader}
}

func (s *Service) Challenge(ctx context.Context, challengerID, opponentID, taskID int64, mode duelsdomain.Mode) (*duelsdomain.Duel, error) {
	t, err := s.tasks.Get(ctx, taskID)
	if err != nil {
		return nil, err
	}
	// Дуэль на задаче с ручной проверкой не может завершиться сама:
	// Win() наступает только от submissions.Graded, а ручная проверка не
	// граничит мгновенно — гонка доедет до таймера при любом исходе (см.
	// Волна 2, Блок 1).
	if !t.AutoCheckable {
		return nil, apperr.Invalid("дуэли возможны только на задачах с автопроверкой")
	}
	if _, err := s.users.GetByID(ctx, opponentID); err != nil {
		return nil, err
	}
	if opponentID == challengerID {
		return nil, apperr.Invalid("нельзя вызвать на дуэль самого себя")
	}

	d, err := duelsdomain.NewDuel(taskID, challengerID, opponentID, mode)
	if err != nil {
		return nil, err
	}
	err = s.tx.WithinTx(ctx, func(q db.Querier) error {
		if err := s.repo.ExpireStalePending(ctx, q, challengerID, opponentID, taskID, time.Now().Add(-duelsdomain.InviteExpiry)); err != nil {
			return err
		}
		if err := s.repo.Save(ctx, q, d); err != nil {
			return err
		}
		return s.publisher.Publish(ctx, q, duelsdomain.Challenged{
			DuelID: d.ID(), ChallengerID: d.ChallengerID(), OpponentID: d.OpponentID(), TaskID: d.TaskID(),
		})
	})
	// Тот же вызов уже ждёт ответа (двойной клик, повтор запроса) — отдаём
	// его же, без второго вызова и второго уведомления сопернику.
	if errors.Is(err, duelsport.ErrPendingExists) {
		existing, findErr := s.repo.FindPending(ctx, challengerID, opponentID, taskID)
		if findErr != nil {
			return nil, findErr
		}
		if existing == nil {
			return nil, apperr.Conflict("вызов этому сопернику по этой задаче только что изменился — повторите")
		}
		return existing, nil
	}
	if err != nil {
		return nil, err
	}
	return d, nil
}

// Rematch создаёт один общий ответный вызов для завершённой гонки. Оба
// участника могут нажать кнопку одновременно: уникальность rematch_of_id
// оставит одну комнату, которую получат оба запроса.
func (s *Service) Rematch(ctx context.Context, userID, sourceID int64) (*duelsdomain.Duel, error) {
	source, err := s.repo.FindByID(ctx, sourceID)
	if err != nil {
		return nil, err
	}
	if source == nil {
		return nil, apperr.NotFound("дуэль не найдена")
	}
	if userID != source.ChallengerID() && userID != source.OpponentID() {
		return nil, apperr.Forbidden("реванш доступен только участникам дуэли")
	}
	if source.StartedAt() == nil || (source.Status() != duelsdomain.StatusFinished && source.Status() != duelsdomain.StatusExpired) {
		return nil, apperr.Invalid("реванш доступен только после завершённой гонки")
	}
	if existing, err := s.repo.FindRematchBySource(ctx, sourceID); err != nil {
		return nil, err
	} else if existing != nil {
		return existing, nil
	}

	opponentID := source.ChallengerID()
	if userID == opponentID {
		opponentID = source.OpponentID()
	}
	d, err := duelsdomain.NewRematch(sourceID, source.TaskID(), userID, opponentID, source.Mode())
	if err != nil {
		return nil, err
	}
	err = s.tx.WithinTx(ctx, func(q db.Querier) error {
		if err := s.repo.ExpireStalePending(ctx, q, userID, opponentID, source.TaskID(), time.Now().Add(-duelsdomain.InviteExpiry)); err != nil {
			return err
		}
		if err := s.repo.Save(ctx, q, d); err != nil {
			return err
		}
		return s.publisher.Publish(ctx, q, duelsdomain.Challenged{
			DuelID: d.ID(), ChallengerID: d.ChallengerID(), OpponentID: d.OpponentID(), TaskID: d.TaskID(),
		})
	})
	if errors.Is(err, duelsport.ErrPendingExists) {
		if existing, findErr := s.repo.FindRematchBySource(ctx, sourceID); findErr != nil {
			return nil, findErr
		} else if existing != nil {
			return existing, nil
		}
		if existing, findErr := s.repo.FindPending(ctx, userID, opponentID, source.TaskID()); findErr != nil {
			return nil, findErr
		} else if existing != nil {
			return existing, nil
		}
	}
	if err != nil {
		return nil, err
	}
	return d, nil
}

// SetPresence принимает heartbeat только от участника комнаты. Явный уход
// помечается present=false; при аварийном закрытии статус сам протухает по
// last_seen_at на чтении.
func (s *Service) SetPresence(ctx context.Context, userID, duelID int64, present bool) error {
	d, err := s.repo.FindByID(ctx, duelID)
	if err != nil {
		return err
	}
	if d == nil {
		return apperr.NotFound("дуэль не найдена")
	}
	if userID != d.ChallengerID() && userID != d.OpponentID() {
		return apperr.Forbidden("доступ только для участников дуэли")
	}
	return s.repo.SetPresence(ctx, duelID, userID, present)
}

// save — сохранение агрегата вне доменного события, одной операцией без
// внешней транзакции (Accept/Decline/Cancel/expireIfNeeded/
// HandleGradedSubmission не публикуют событие сами через outbox — Duel не
// шлёт наружу ничего, кроме Challenged при создании).
func (s *Service) save(ctx context.Context, d *duelsdomain.Duel) error {
	return s.tx.WithinTx(ctx, func(q db.Querier) error {
		return s.repo.Save(ctx, q, d)
	})
}

// getAndExpire — тот же поиск+ленивый Expire, что и в application/query.Get;
// продублирован здесь (не вызывает query.Service), чтобы command не зависел
// от query внутри одного и того же модуля — небольшое дублирование дешевле
// кросс-слойной связи, которая ничего не покупает взамен.
func (s *Service) getAndExpire(ctx context.Context, id int64) (*duelsdomain.Duel, error) {
	d, err := s.repo.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if d == nil {
		return nil, apperr.NotFound("дуэль не найдена")
	}
	if d.Expire(time.Now()) {
		if err := s.save(ctx, d); err != nil {
			if !errors.Is(err, duelsport.ErrNotPending) {
				return nil, err
			}
			// Параллельный запрос уже перевёл вызов (принял или погасил) —
			// перечитываем, а не затираем его переход своим.
			if d, err = s.repo.FindByID(ctx, id); err != nil {
				return nil, err
			}
			if d == nil {
				return nil, apperr.NotFound("дуэль не найдена")
			}
		}
	}
	return d, nil
}

func (s *Service) Accept(ctx context.Context, userID, id int64) (*duelsdomain.Duel, error) {
	d, err := s.getAndExpire(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := d.Accept(userID); err != nil {
		return nil, err
	}
	if err := s.tx.WithinTx(ctx, func(q db.Querier) error {
		if err := s.repo.Save(ctx, q, d); err != nil {
			return err
		}
		return s.publisher.Publish(ctx, q, duelsdomain.Accepted{
			DuelID: d.ID(), ChallengerID: d.ChallengerID(), OpponentID: d.OpponentID(),
			TaskID: d.TaskID(), StartedAt: *d.StartedAt(),
		})
	}); err != nil {
		return nil, err
	}
	return d, nil
}

func (s *Service) Decline(ctx context.Context, userID, id int64) (*duelsdomain.Duel, error) {
	d, err := s.getAndExpire(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := d.Decline(userID); err != nil {
		return nil, err
	}
	if err := s.save(ctx, d); err != nil {
		return nil, err
	}
	return d, nil
}

func (s *Service) Cancel(ctx context.Context, userID, id int64) (*duelsdomain.Duel, error) {
	d, err := s.getAndExpire(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := d.Cancel(userID); err != nil {
		return nil, err
	}
	if err := s.save(ctx, d); err != nil {
		return nil, err
	}
	return d, nil
}

// Concede — капитуляция активной дуэли (см. duelsdomain.Duel.Concede):
// тот же атомарный путь разрешения, что и обычная победа, — сдача обязана
// стоить ровно столько же, не больше и не меньше.
func (s *Service) Concede(ctx context.Context, userID, id int64) (*duelsdomain.Duel, error) {
	d, err := s.getAndExpire(ctx, id)
	if err != nil {
		return nil, err
	}
	winnerID, err := d.Concede(userID)
	if err != nil {
		return nil, err
	}
	if err := s.resolveWithWinner(ctx, d, winnerID, duelsdomain.StatusFinished); err != nil {
		return nil, err
	}
	return d, nil
}

// HandleGradedSubmission — подписчик события submissions.Graded (см.
// adapters/in/consumer): если у автора сабмита есть активная дуэль по этой
// же задаче и сабмит зачтён, он и есть победитель гонки. Тихо ничего не
// делает, если дуэли нет — большинство Graded-событий с дуэлями вообще не
// связаны.
func (s *Service) HandleGradedSubmission(ctx context.Context, userID, taskID int64, passed bool) error {
	if !passed {
		return nil
	}
	d, err := s.repo.FindActiveByParticipantAndTask(ctx, userID, taskID)
	if err != nil {
		return err
	}
	if d == nil {
		return nil
	}
	// Win — валидация и мутация в памяти (участник? ещё активна?); само
	// сохранение идёт через ResolveActiveDuel ниже, не Save — тот же
	// атомарный CAS-переход, что и у истечения таймера (см.
	// application/query, resolveExpiry), на случай если оба участника
	// умудрятся сдать зачтённое решение одновременно.
	if err := d.Win(userID); err != nil {
		return err
	}
	return s.resolveWithWinner(ctx, d, userID, duelsdomain.StatusFinished)
}

// resolveWithWinner — считает снимок рейтинга (только ranked) и атомарно
// проводит переход через ResolveActiveDuel вместе с публикацией
// duels.Finished (см. Волна 2, Блок 5) — общий хвост для обычной победы
// (HandleGradedSubmission) и капитуляции (Concede), обе с
// newStatus=finished. Истечение таймера использует ту же схему, но своей
// копией в application/query (см. там же, почему не общий код: command и
// query друг от друга не зависят).
func (s *Service) resolveWithWinner(ctx context.Context, d *duelsdomain.Duel, winnerID int64, newStatus duelsdomain.Status) error {
	loserID := d.ChallengerID()
	if winnerID == loserID {
		loserID = d.OpponentID()
	}

	return s.tx.WithinTx(ctx, func(q db.Querier) error {
		outcome := duelsport.ResolveOutcome{WinnerID: &winnerID, FinishedAt: time.Now(), FinishReason: d.FinishReason()}
		var eloDelta *int
		if d.Mode() == duelsdomain.ModeRanked {
			// Рейтинги "до" — под блокировкой, в той же транзакции, что и
			// запись "после": две одновременно разрешаемые дуэли одного
			// игрока иначе посчитали бы дельту от одного и того же рейтинга.
			ratings, err := s.repo.LockRatings(ctx, q, winnerID, loserID)
			if err != nil {
				return err
			}
			delta := outcome.ApplyElo(d.ChallengerID(), winnerID,
				duelsport.RatingOr(ratings, winnerID, defaultRating), duelsport.RatingOr(ratings, loserID, defaultRating))
			eloDelta = &delta
		}
		ok, err := s.repo.ResolveActiveDuel(ctx, q, d.ID(), d.ChallengerID(), d.OpponentID(), newStatus, outcome)
		if err != nil || !ok {
			return err
		}
		return s.publisher.Publish(ctx, q, duelsdomain.Finished{
			DuelID: d.ID(), ChallengerID: d.ChallengerID(), OpponentID: d.OpponentID(),
			WinnerID: &winnerID, Mode: d.Mode(), EloDelta: eloDelta,
		})
	})
}
