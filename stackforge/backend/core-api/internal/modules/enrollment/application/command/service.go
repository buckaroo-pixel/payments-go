// Package command — операции enrollment, которые мутируют состояние
// (Enroll/RecomputeProgress). Не выставлены напрямую как HTTP-эндпоинты —
// вызываются другими модулями (invites при погашении приглашения,
// submissions после каждого зачтённого сабмита).
package command

import (
	"context"
	"errors"
	"time"

	enrollmentport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/enrollment/application/port"
	enrollmentdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/enrollment/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
)

type Service struct {
	repo      enrollmentport.Repository
	tx        db.Transactor
	publisher enrollmentport.EventPublisher
	courses   enrollmentport.CourseReader
}

func NewService(repo enrollmentport.Repository, tx db.Transactor, publisher enrollmentport.EventPublisher, coursesReader enrollmentport.CourseReader) *Service {
	return &Service{repo: repo, tx: tx, publisher: publisher, courses: coursesReader}
}

// Enroll идемпотентен: если запись уже есть — просто возвращает её, без
// повторного события, в том числе когда два запроса записывают одного и
// того же студента одновременно (ON CONFLICT в репозитории — проигравший
// получает уже созданную запись, а не 500). Существование курса
// проверяется явно через CourseReader, а не только полагаясь на FK-ошибку.
func (s *Service) Enroll(ctx context.Context, userID, courseID int64) (*enrollmentdomain.Enrollment, error) {
	if _, err := s.courses.Get(ctx, courseID); err != nil {
		return nil, err
	}

	existing, err := s.repo.FindByUserAndCourse(ctx, userID, courseID)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return existing, nil
	}

	e := enrollmentdomain.NewEnrollment(userID, courseID)
	if err := s.tx.WithinTx(ctx, func(q db.Querier) error {
		if err := s.repo.Save(ctx, q, e); err != nil {
			return err
		}
		return s.publisher.Publish(ctx, q, enrollmentdomain.StudentEnrolled{
			EnrollmentID: e.ID(), UserID: e.UserID(), CourseID: e.CourseID(), EnrolledAt: e.EnrolledAt(),
		})
	}); err != nil {
		if errors.Is(err, enrollmentport.ErrCourseNotFound) {
			return nil, apperr.NotFound(err.Error())
		}
		if errors.Is(err, enrollmentport.ErrAlreadyEnrolled) {
			existing, findErr := s.repo.FindByUserAndCourse(ctx, userID, courseID)
			if findErr != nil {
				return nil, findErr
			}
			if existing != nil {
				return existing, nil
			}
		}
		return nil, err
	}
	return e, nil
}

// Unenroll снимает запись пользователя с курса (действие админа). Идемпотентно:
// записи не было — не ошибка. Сдачи остаются, при повторной записи
// прогресс считается заново по ним.
func (s *Service) Unenroll(ctx context.Context, userID, courseID int64) error {
	_, err := s.repo.Delete(ctx, userID, courseID)
	return err
}

// RecomputeProgress пересчитывает прогресс по уже посчитанным снаружи
// счётчикам (сколько задач пройдено из скольких всего) — enrollment
// намеренно не знает про Task/Submission, чтобы не тянуть обратную
// зависимость (submissions и так зависит от enrollment, а не наоборот).
// Вызывается из submissions после каждого успешного сабмита — это
// единственный способ поменять прогресс, ручного PATCH больше нет.
func (s *Service) RecomputeProgress(ctx context.Context, userID, courseID int64, passedTasks, totalTasks int) (*enrollmentdomain.Enrollment, error) {
	e, err := s.repo.FindByUserAndCourse(ctx, userID, courseID)
	if err != nil {
		return nil, err
	}
	if e == nil {
		return nil, apperr.NotFound("энролл не найден")
	}

	pct := 0
	if totalTasks > 0 {
		pct = passedTasks * 100 / totalTasks
	}
	progress, err := enrollmentdomain.NewProgress(pct)
	if err != nil {
		return nil, err
	}

	if !e.UpdateProgress(progress, time.Now()) {
		// Повторное решение уже решённой задачи прогресс не меняет — ни
		// записи, ни ProgressUpdated (лидерборд и так актуален).
		return e, nil
	}
	if err := s.tx.WithinTx(ctx, func(q db.Querier) error {
		if err := s.repo.Save(ctx, q, e); err != nil {
			return err
		}
		return s.publisher.Publish(ctx, q, enrollmentdomain.ProgressUpdated{
			EnrollmentID: e.ID(), UserID: e.UserID(), CourseID: e.CourseID(),
			Progress: e.Progress().Int(), UpdatedAt: e.UpdatedAt(),
		})
	}); err != nil {
		return nil, err
	}
	return e, nil
}
