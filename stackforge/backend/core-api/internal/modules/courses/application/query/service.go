// Package query — операции courses, которые только читают (List/Get).
// Это порт, на который целятся cross-module reader-интерфейсы соседей
// (например tasks.CourseReader) — они видят только query.Service, не
// command.Service, потому что им нужно лишь прочитать курс.
package query

import (
	"context"

	coursesport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/courses/application/port"
	coursesdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/courses/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
)

type Service struct {
	repo coursesport.Repository
}

func NewService(repo coursesport.Repository) *Service {
	return &Service{repo: repo}
}

func (s *Service) List(ctx context.Context) ([]*coursesdomain.Course, error) {
	return s.repo.List(ctx)
}

func (s *Service) Get(ctx context.Context, id int64) (*coursesdomain.Course, error) {
	c, err := s.repo.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if c == nil {
		return nil, apperr.NotFound("курс не найден")
	}
	return c, nil
}

// Search — курсы по названию/описанию; черновики отдаются только при
// includeDrafts (admin).
func (s *Service) Search(ctx context.Context, q string, includeDrafts bool, limit int) ([]*coursesdomain.Course, error) {
	return s.repo.Search(ctx, q, includeDrafts, limit)
}

func (s *Service) ListDraftIDs(ctx context.Context) ([]int64, error) {
	return s.repo.ListDraftIDs(ctx)
}
