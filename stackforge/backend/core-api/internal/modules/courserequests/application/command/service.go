// Package command — Create (владелец потока или admin), Claim/Close (admin).
package command

import (
	"context"
	"time"

	crport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/courserequests/application/port"
	crdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/courserequests/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
)

type Service struct {
	repo   crport.Repository
	tx     db.Transactor
	groups crport.GroupReader
}

func NewService(repo crport.Repository, tx db.Transactor, groups crport.GroupReader) *Service {
	return &Service{repo: repo, tx: tx, groups: groups}
}

// Create — заявку по потоку подаёт его владелец (или admin); курс берётся
// из потока, а не от клиента, чтобы заявка не могла указать чужой курс.
func (s *Service) Create(ctx context.Context, actorID int64, actorIsAdmin bool, groupID int64, body string) (*crdomain.CourseRequest, error) {
	g, err := s.groups.Get(ctx, groupID)
	if err != nil {
		return nil, err
	}
	if g == nil {
		return nil, apperr.NotFound("поток не найден")
	}
	if !actorIsAdmin && g.OwnerID != actorID {
		return nil, apperr.Forbidden("это не ваш поток")
	}
	r, err := crdomain.NewCourseRequest(groupID, g.CourseID, actorID, body)
	if err != nil {
		return nil, err
	}
	// Повтор той же заявки (двойной клик, повтор после обрыва) в пределах
	// duplicateWindow — та же заявка, без второй строки у админа.
	var dup *crdomain.CourseRequest
	if err := s.tx.WithinTx(ctx, func(q db.Querier) error {
		var err error
		if dup, err = s.repo.FindDuplicate(ctx, q, r, time.Now().Add(-duplicateWindow)); err != nil || dup != nil {
			return err
		}
		return s.repo.Save(ctx, q, r)
	}); err != nil {
		return nil, err
	}
	if dup != nil {
		return dup, nil
	}
	return r, nil
}

// duplicateWindow — окно, в котором такая же заявка от того же автора по
// тому же потоку считается повтором, а не новой заявкой.
const duplicateWindow = 10 * time.Minute

func (s *Service) Claim(ctx context.Context, adminID, id int64) error {
	return s.transition(ctx, id, func(r *crdomain.CourseRequest) error { return r.Claim(adminID) })
}

func (s *Service) Close(ctx context.Context, id int64) error {
	return s.transition(ctx, id, func(r *crdomain.CourseRequest) error { return r.Close() })
}

func (s *Service) transition(ctx context.Context, id int64, apply func(*crdomain.CourseRequest) error) error {
	r, err := s.repo.FindByID(ctx, id)
	if err != nil {
		return err
	}
	if r == nil {
		return apperr.NotFound("заявка не найдена")
	}
	if err := apply(r); err != nil {
		return err
	}
	return s.tx.WithinTx(ctx, func(q db.Querier) error { return s.repo.Save(ctx, q, r) })
}
