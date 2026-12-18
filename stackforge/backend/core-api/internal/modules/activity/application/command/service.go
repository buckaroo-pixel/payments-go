// Package command — единственный писатель ленты активности: Record*
// методы, вызываемые только из adapters/in/consumer в ответ на реальные
// доменные события (submissions.Graded, duels.Finished). Никакого HTTP
// доступа на запись — лента не редактируется руками, только проекцией (см.
// CLAUDE.md, Волна 2, Блок 5).
package command

import (
	"context"
	"fmt"

	activityport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/activity/application/port"
	activitydomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/activity/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
)

type Service struct {
	repo        activityport.Repository
	tx          db.Transactor
	tasks       activityport.TaskReader
	lessons     activityport.LessonReader
	submissions activityport.SubmissionsReader
	rank        activityport.RankReader
	duelRating  activityport.DuelRatingReader
}

func NewService(
	repo activityport.Repository, tx db.Transactor,
	tasks activityport.TaskReader, lessons activityport.LessonReader,
	submissions activityport.SubmissionsReader, rank activityport.RankReader, duelRating activityport.DuelRatingReader,
) *Service {
	return &Service{repo: repo, tx: tx, tasks: tasks, lessons: lessons, submissions: submissions, rank: rank, duelRating: duelRating}
}

// RecordSubmissionPassed — обрабатывает submissions.Graded с Passed=true и
// DryRun=false (см. adapters/in/consumer). Пишет строки только за ПЕРВОЕ
// прохождение задачи — ровно тогда задача что-то добавляет к карьерным
// очкам; повторное решение уже решённой задачи в ленту не попадает вовсе
// (попытка остаётся в истории сабмитов, но "+N" второй раз — ложь, очков
// за него не начисляется). Проверка первого прохождения и закрытия урока
// детерминирована по сабмитам (id первого зачёта), а не по "сейчас": не
// зависит от того, насколько отстал консьюмер и сколько раз пришло
// событие. Ключи дедупликации строк (см. activitydomain.TaskKey и др.)
// страхуют повторную доставку, когда отметка core.event_processed не
// успела записаться. Все записи одной транзакцией — либо все, либо ни одной.
func (s *Service) RecordSubmissionPassed(ctx context.Context, userID, taskID, submissionID int64) error {
	t, err := s.tasks.Get(ctx, taskID)
	if err != nil {
		return fmt.Errorf("сдача зачтена (user=%d, task=%d): %w", userID, taskID, err)
	}

	firsts, err := s.submissions.FirstPassedSubmissionIDs(ctx, userID, []int64{taskID})
	if err != nil {
		return err
	}
	if first, ok := firsts[taskID]; !ok || first != submissionID {
		// Задача уже была решена раньше этим пользователем (или сабмит не
		// зачтён вовсе) — очков не прибавилось, ни урок, ни ранг от этой
		// сдачи не меняются.
		return nil
	}

	var closedLesson *activityport.Lesson
	if t.LessonID != nil {
		closedLesson, err = s.lessonClosedBy(ctx, userID, *t.LessonID, submissionID)
		if err != nil {
			return err
		}
	}

	points, err := s.submissions.DojoPoints(ctx, userID)
	if err != nil {
		return err
	}
	_, prevKyu, prevDan, found, err := s.repo.RankSnapshot(ctx, userID)
	if err != nil {
		return err
	}
	newKyu, err := s.rank.Kyu(ctx, userID)
	if err != nil {
		return err
	}
	// Кю считается от 10 (новичок) до 1 (мастер) — рост означает, что число
	// СТАЛО МЕНЬШЕ (см. rankdomain, package doc). !found — снимка ещё не
	// было, первое событие не считается ростом, только точкой отсчёта.
	kyuIncreased := found && prevKyu != nil && newKyu < *prevKyu

	return s.tx.WithinTx(ctx, func(q db.Querier) error {
		entry := activitydomain.NewEntry(userID, activitydomain.KindSubmissionPassed,
			fmt.Sprintf("сдана задача «%s»", t.Title), pointsGain(t.Points), activitydomain.TaskKey(taskID))
		if _, err := s.repo.Save(ctx, q, entry); err != nil {
			return err
		}

		if closedLesson != nil {
			le := activitydomain.NewEntry(userID, activitydomain.KindLessonClosed,
				fmt.Sprintf("закрыт урок «%s»", closedLesson.Title), "", activitydomain.LessonKey(closedLesson.ID))
			if _, err := s.repo.Save(ctx, q, le); err != nil {
				return err
			}
		}

		if kyuIncreased {
			re := activitydomain.NewEntry(userID, activitydomain.KindRankIncreased,
				fmt.Sprintf("ранг вырос — %d кю", newKyu), "", activitydomain.KyuKey(newKyu))
			if _, err := s.repo.Save(ctx, q, re); err != nil {
				return err
			}
		}

		return s.repo.SaveRankSnapshot(ctx, q, userID, points, &newKyu, prevDan)
	})
}

// pointsGain — "+N" за задачу; задача без очков (N=0) строку сдачи всё
// равно даёт, но без плашки.
func pointsGain(points int) string {
	if points <= 0 {
		return ""
	}
	return fmt.Sprintf("+%d", points)
}

// lessonClosedBy — урок, если именно сабмит submissionID его закрыл: у
// каждой задачи урока есть первый зачёт, и самый поздний из них — этот
// сабмит. nil — урок ещё не закрыт или был закрыт раньше (повторное
// решение задачи давно закрытого урока его второй раз не "закрывает").
// Не синтез на лету для чтения (см. CLAUDE.md, "лента — проекция или
// ничего") — вызывается только из записи в проекцию по настоящему событию.
func (s *Service) lessonClosedBy(ctx context.Context, userID, lessonID, submissionID int64) (*activityport.Lesson, error) {
	l, err := s.lessons.Get(ctx, lessonID)
	if err != nil {
		return nil, err
	}
	if len(l.TaskIDs) == 0 {
		return nil, nil
	}
	firsts, err := s.submissions.FirstPassedSubmissionIDs(ctx, userID, l.TaskIDs)
	if err != nil {
		return nil, err
	}
	var last int64
	for _, id := range l.TaskIDs {
		first, ok := firsts[id]
		if !ok {
			return nil, nil
		}
		last = max(last, first)
	}
	if last != submissionID {
		return nil, nil
	}
	return l, nil
}

// RecordDuelFinished — обрабатывает duels.Finished (см. adapters/in/consumer):
// пишет "дуэль сыграна" каждому участнику со своей стороны исхода, и
// проверяет рост дана для победителя ranked-дуэли.
// Строка "дуэль сыграна" — одна на дуэль у каждого участника (ключ
// activitydomain.DuelKey): участники пишутся двумя транзакциями, и ретрай
// после сбоя на втором не дублирует строку первому.
func (s *Service) RecordDuelFinished(ctx context.Context, duelID, challengerID, opponentID int64, winnerID *int64, ranked bool, eloDelta *int) error {
	if err := s.recordDuelForParticipant(ctx, duelID, challengerID, winnerID, ranked, eloDelta); err != nil {
		return err
	}
	return s.recordDuelForParticipant(ctx, duelID, opponentID, winnerID, ranked, eloDelta)
}

func (s *Service) recordDuelForParticipant(ctx context.Context, duelID, userID int64, winnerID *int64, ranked bool, eloDelta *int) error {
	won := winnerID != nil && *winnerID == userID
	lost := winnerID != nil && *winnerID != userID

	title, gain := "дуэль сыграна — ничья", ""
	if won {
		title = "дуэль сыграна — победа"
		if ranked && eloDelta != nil {
			gain = fmt.Sprintf("+%d Эло", *eloDelta)
		}
	} else if lost {
		title = "дуэль сыграна — поражение"
		if ranked && eloDelta != nil {
			gain = fmt.Sprintf("−%d Эло", *eloDelta)
		}
	}

	var newDan *int
	danIncreased := false
	var prevPoints int
	var prevKyu, prevDan *int
	var found bool
	if won && ranked {
		rating, err := s.duelRating.Rating(ctx, userID)
		if err != nil {
			return err
		}
		if dan, ok := s.rank.Dan(rating); ok {
			newDan = &dan
		}
		prevPoints, prevKyu, prevDan, found, err = s.repo.RankSnapshot(ctx, userID)
		if err != nil {
			return err
		}
		danIncreased = newDan != nil && (!found || prevDan == nil || *newDan > *prevDan)
	}

	return s.tx.WithinTx(ctx, func(q db.Querier) error {
		entry := activitydomain.NewEntry(userID, activitydomain.KindDuelPlayed, title, gain, activitydomain.DuelKey(duelID))
		if _, err := s.repo.Save(ctx, q, entry); err != nil {
			return err
		}
		if !danIncreased {
			return nil
		}
		re := activitydomain.NewEntry(userID, activitydomain.KindRankIncreased, fmt.Sprintf("ранг вырос — %d дан", *newDan), "", activitydomain.DanKey(*newDan))
		if _, err := s.repo.Save(ctx, q, re); err != nil {
			return err
		}
		if !found {
			// Первая рейтинговая победа этого пользователя вообще — снимка
			// очков додзё ещё не было, 0 безопасная отправная точка (первая
			// же сдача задачи пересчитает его правильно).
			prevPoints = 0
		}
		return s.repo.SaveRankSnapshot(ctx, q, userID, prevPoints, prevKyu, newDan)
	})
}
