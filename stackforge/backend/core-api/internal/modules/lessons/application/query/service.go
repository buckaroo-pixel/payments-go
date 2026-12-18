// Package query — операции lessons, которые только читают
// (ListByCourse/Get). Get здесь же используется platform/httpserver для
// составного эндпоинта урок+практика (см. package doc в domain).
package query

import (
	"context"

	lessonsport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/lessons/application/port"
	lessonsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/lessons/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
)

type Service struct {
	repo    lessonsport.Repository
	courses lessonsport.CourseReader
}

func NewService(repo lessonsport.Repository, coursesReader lessonsport.CourseReader) *Service {
	return &Service{repo: repo, courses: coursesReader}
}

// CountByCourses — число уроков каждого курса (экран «Курсы»), без
// выгрузки самих уроков; includeDrafts=false — только опубликованные.
func (s *Service) CountByCourses(ctx context.Context, courseIDs []int64, includeDrafts bool) (map[int64]int, error) {
	return s.repo.CountByCourses(ctx, courseIDs, includeDrafts)
}

// AllHiddenIDs — id всех уроков-черновиков платформы.
func (s *Service) AllHiddenIDs(ctx context.Context) ([]int64, error) {
	return s.repo.ListAllHiddenIDs(ctx)
}

// HiddenIDsByCourses — id уроков-черновиков по курсам (см. порт).
func (s *Service) HiddenIDsByCourses(ctx context.Context, courseIDs []int64) (map[int64][]int64, error) {
	return s.repo.ListHiddenIDsByCourses(ctx, courseIDs)
}

// OutlinesByCourses — оглавление курсов без теории, одним запросом
// (витрина «Курсы»). Существование курсов не проверяет: id приходят из
// уже прочитанных строк.
func (s *Service) OutlinesByCourses(ctx context.Context, courseIDs []int64) (map[int64][]lessonsdomain.Outline, error) {
	return s.repo.ListOutlinesByCourses(ctx, courseIDs)
}

// ListModules — разделы курса в порядке автора. Существование курса не
// проверяет: id приходит из уже прочитанного оглавления.
func (s *Service) ListModules(ctx context.Context, courseID int64) ([]*lessonsdomain.Module, error) {
	return s.repo.ListModulesByCourse(ctx, courseID)
}

func (s *Service) ListByCourse(ctx context.Context, courseID int64) ([]*lessonsdomain.Lesson, error) {
	if _, err := s.courses.Get(ctx, courseID); err != nil {
		return nil, err
	}
	return s.repo.ListByCourse(ctx, courseID)
}

func (s *Service) Get(ctx context.Context, id int64) (*lessonsdomain.Lesson, error) {
	l, err := s.repo.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if l == nil {
		return nil, apperr.NotFound("урок не найден")
	}
	return l, nil
}
