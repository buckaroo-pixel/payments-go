package postgres

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	submissionsport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/submissions/application/port"
	submissionsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/submissions/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db/dbtest"
)

func isInvalid(err error) bool {
	e, ok := apperr.As(err)
	return ok && e.Kind == apperr.KindInvalid
}

// Первый зачёт — самый ранний зачтённый НЕ пробный сабмит; повторные
// решения и пробные запуски его не сдвигают, у нерешённой задачи ключа нет.
func TestFirstPassedSubmissionIDs(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	r := NewRepository(pool)
	userID := dbtest.User(t, pool)
	solved, unsolved := dbtest.Task(t, pool), dbtest.Task(t, pool)

	insert := func(task int64, status string, dry bool) int64 {
		var id int64
		if err := pool.QueryRow(ctx, `INSERT INTO core.submissions (task_id, user_id, status, dry_run) VALUES ($1,$2,$3,$4) RETURNING id`,
			task, userID, status, dry).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	insert(solved, "passed", true) // пробный зачёт раньше настоящего — не считается
	insert(solved, "failed", false)
	first := insert(solved, "passed", false)
	insert(solved, "passed", false) // повторное решение
	insert(unsolved, "failed", false)

	got, err := r.FirstPassedSubmissionIDs(ctx, userID, []int64{solved, unsolved})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[solved] != first {
		t.Fatalf("первые зачёты = %v, ожидали {%d: %d}", got, solved, first)
	}
}

// Две одновременные ручные оценки одного сабмита: проходит ровно одна,
// вторая получает ErrAlreadyGraded — иначе обе опубликовали бы Graded
// (два уведомления, второй вердикт поверх первого).
func TestSaveGradeIsAtomic(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	r := NewRepository(pool)
	userID := dbtest.User(t, pool)
	graderA, graderB := dbtest.User(t, pool), dbtest.User(t, pool)
	taskID := dbtest.Task(t, pool)

	var subID int64
	if err := pool.QueryRow(ctx, `INSERT INTO core.submissions (task_id, user_id, status, dry_run) VALUES ($1,$2,'manual_review',false) RETURNING id`,
		taskID, userID).Scan(&subID); err != nil {
		t.Fatal(err)
	}

	comment := "не тот каталог"
	verdicts := []struct {
		grader int64
		passed bool
	}{{graderA, true}, {graderB, false}}

	var wg sync.WaitGroup
	errs := make([]error, len(verdicts))
	for i, v := range verdicts {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sub, err := r.FindByID(ctx, subID)
			if err != nil {
				errs[i] = err
				return
			}
			if err := sub.Grade(v.grader, v.passed, &comment); err != nil {
				errs[i] = err
				return
			}
			errs[i] = r.Save(ctx, pool, sub)
		}()
	}
	wg.Wait()

	ok, conflicts := 0, 0
	for _, err := range errs {
		switch {
		case err == nil:
			ok++
		case errors.Is(err, submissionsport.ErrAlreadyGraded):
			conflicts++
		case isInvalid(err):
			conflicts++ // домен уже видит оценённый сабмит
		default:
			t.Fatalf("неожиданная ошибка: %v", err)
		}
	}
	// Обе горутины могли прочитать manual_review (тогда одна упрётся в
	// условие UPDATE) — или вторая прочитала уже оценённый сабмит и её
	// отклонил домен; в обоих случаях успешная запись ровно одна.
	if ok != 1 {
		t.Fatalf("успешных оценок %d (конфликтов %d), ожидали ровно одну", ok, conflicts)
	}

	// Повторная оценка уже оценённого — отказ на уровне репозитория, даже
	// если агрегат в памяти ещё считает себя manual_review.
	stale := submissionsdomain.Hydrate(subID, taskID, userID, submissionsdomain.StatusManualReview, nil, nil, nil, nil, nil, false, nil, nil, time.Time{}, time.Time{})
	if err := stale.Grade(graderA, true, nil); err != nil {
		t.Fatal(err)
	}
	if err := r.Save(ctx, pool, stale); !errors.Is(err, submissionsport.ErrAlreadyGraded) {
		t.Fatalf("повторная оценка: %v, ожидали ErrAlreadyGraded", err)
	}
}
