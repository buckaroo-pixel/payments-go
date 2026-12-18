// Package command — операции reviews, которые меняют состояние.
package command

import (
	"context"

	reviewsport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/reviews/application/port"
	reviewsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/reviews/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
)

type Service struct {
	repo        reviewsport.Repository
	tx          db.Transactor
	courses     reviewsport.CourseReader
	enrollments reviewsport.EnrollmentReader
}

func NewService(repo reviewsport.Repository, tx db.Transactor, courses reviewsport.CourseReader, enrollments reviewsport.EnrollmentReader) *Service {
	return &Service{repo: repo, tx: tx, courses: courses, enrollments: enrollments}
}

// Rate оставляет или правит отзыв пользователя о курсе. Отзывы бывают только у
// платформенных курсов (рейтинг нужен витрине, вузовский курс покупает вуз), и
// оставить его может тот, кто записан и уже начал курс (прогресс больше нуля).
// Это итоговое состояние (PUT): повтор ничего не плодит.
func (s *Service) Rate(ctx context.Context, userID, courseID int64, rating int, body string) (*reviewsdomain.Review, error) {
	course, err := s.courses.Get(ctx, courseID)
	if err != nil {
		return nil, err
	}
	if !course.Platform {
		return nil, apperr.Invalid("отзывы есть только у платформенных курсов")
	}
	enrolled, progress, err := s.enrollments.Progress(ctx, userID, courseID)
	if err != nil {
		return nil, err
	}
	if !enrolled || progress == 0 {
		return nil, apperr.Forbidden("оставить отзыв можно, когда вы начали проходить курс")
	}
	r, err := reviewsdomain.NewReview(courseID, userID, rating, body)
	if err != nil {
		return nil, err
	}
	if err := s.tx.WithinTx(ctx, func(q db.Querier) error { return s.repo.Upsert(ctx, q, r) }); err != nil {
		return nil, err
	}
	return r, nil
}

// Remove удаляет отзыв пользователя о курсе (свой — автор, чужой — админ,
// решение о праве принимает HTTP-слой). Повторное удаление — не ошибка.
func (s *Service) Remove(ctx context.Context, userID, courseID int64) error {
	_, err := s.repo.Delete(ctx, courseID, userID)
	return err
}
