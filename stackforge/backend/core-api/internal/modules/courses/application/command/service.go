// Package command — операции courses, которые мутируют состояние
// (Create/Update/Delete). Публикует доменные события через тот же порт
// db.Transactor+coursesport.EventPublisher, что и остальные модули.
package command

import (
	"context"
	"errors"
	"fmt"

	coursesport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/courses/application/port"
	coursesdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/courses/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
)

type Service struct {
	repo      coursesport.Repository
	tx        db.Transactor
	publisher coursesport.EventPublisher
	// guard — проверка содержимого перед тем, как курс станет платформенным или
	// будет опубликован платформенным; задаётся после сборки соседей
	// (SetContentGuard): tasks строится позже courses.
	guard coursesport.ContentGuard
}

// SetContentGuard подключает проверку содержимого курса (см. coursesport.ContentGuard).
func (s *Service) SetContentGuard(g coursesport.ContentGuard) { s.guard = g }

// checkNoManualTasks — у платформенного курса не должно быть задач с ручной проверкой:
// преподавателя нет, сдача повисла бы в очереди, которую никто не видит.
func (s *Service) checkNoManualTasks(ctx context.Context, c *coursesdomain.Course) error {
	if s.guard == nil || !c.Platform() || c.ID() == 0 {
		return nil
	}
	n, err := s.guard.ManualCheckTasks(ctx, c.ID())
	if err != nil {
		return err
	}
	if n > 0 {
		return apperr.Invalid(fmt.Sprintf("в курсе %d задач с ручной проверкой, а у платформенного курса нет преподавателя: переведите их на автоматическую проверку", n))
	}
	return nil
}

func NewService(repo coursesport.Repository, tx db.Transactor, publisher coursesport.EventPublisher) *Service {
	return &Service{repo: repo, tx: tx, publisher: publisher}
}

// Create заводит курс-черновик; offer — аудитория и цена (нулевое значение —
// вузовский бесплатный курс, как все курсы до платформенных).
func (s *Service) Create(ctx context.Context, slugStr, title, description string, highlights []string, courseType string, offer coursesdomain.Offer) (*coursesdomain.Course, error) {
	slug, err := coursesdomain.NewSlug(slugStr)
	if err != nil {
		return nil, err
	}
	c, err := coursesdomain.NewCourse(slug, title, description, coursesdomain.Type(courseType))
	if err != nil {
		return nil, err
	}
	if err := c.SetHighlights(highlights); err != nil {
		return nil, err
	}
	if err := c.ApplyOffer(offer); err != nil {
		return nil, err
	}

	if err := s.tx.WithinTx(ctx, func(q db.Querier) error {
		if err := s.repo.Save(ctx, q, c); err != nil {
			return err
		}
		return s.publisher.Publish(ctx, q, coursesdomain.CourseCreated{CourseID: c.ID(), Slug: c.Slug().String()})
	}); err != nil {
		if errors.Is(err, coursesport.ErrSlugExists) {
			return nil, apperr.Conflict(err.Error())
		}
		return nil, err
	}
	return c, nil
}

// Update правит название и описание; highlights == nil — хайлайты не менять;
// audience/priceRub == nil — не менять соответствующее.
func (s *Service) Update(ctx context.Context, id int64, title, description string, highlights *[]string, audience *string, priceRub *int) (*coursesdomain.Course, error) {
	c, err := s.repo.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if c == nil {
		return nil, apperr.NotFound("курс не найден")
	}

	if err := c.Rename(title, description); err != nil {
		return nil, err
	}
	if highlights != nil {
		if err := c.SetHighlights(*highlights); err != nil {
			return nil, err
		}
	}
	if audience != nil || priceRub != nil {
		offer := coursesdomain.Offer{PriceRub: c.PriceRub()}
		if audience != nil {
			offer.Audience = coursesdomain.Audience(*audience)
		}
		if priceRub != nil {
			offer.PriceRub = *priceRub
		}
		if err := c.ApplyOffer(offer); err != nil {
			return nil, err
		}
		// Курс стал платформенным: ручная проверка в нём недопустима.
		if err := s.checkNoManualTasks(ctx, c); err != nil {
			return nil, err
		}
	}
	if err := s.tx.WithinTx(ctx, func(q db.Querier) error {
		return s.repo.Save(ctx, q, c)
	}); err != nil {
		return nil, err
	}
	return c, nil
}

// Publish — draft -> live (см. domain, Course.Publish).
func (s *Service) Publish(ctx context.Context, id int64) (*coursesdomain.Course, error) {
	// Платформенный курс публикуется только без ручной проверки (на случай, если
	// задачу с ручной проверкой завели до того, как курс стал платформенным).
	c, err := s.repo.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if c != nil {
		if err := s.checkNoManualTasks(ctx, c); err != nil {
			return nil, err
		}
	}
	return s.transition(ctx, id, (*coursesdomain.Course).Publish)
}

// Archive — live -> archived (см. domain, Course.Archive).
func (s *Service) Archive(ctx context.Context, id int64) (*coursesdomain.Course, error) {
	return s.transition(ctx, id, (*coursesdomain.Course).Archive)
}

// Unarchive — archived -> live (см. domain, Course.Unarchive).
func (s *Service) Unarchive(ctx context.Context, id int64) (*coursesdomain.Course, error) {
	return s.transition(ctx, id, (*coursesdomain.Course).Unarchive)
}

// transition — общий хвост Publish/Archive/Unarchive: найти, применить
// переход домена (сам проверяет допустимость), сохранить. Переходов состояния
// три, и все устроены одинаково — отдельный метод вместо тройного
// копирования find+apply+save.
func (s *Service) transition(ctx context.Context, id int64, apply func(*coursesdomain.Course) error) (*coursesdomain.Course, error) {
	c, err := s.repo.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if c == nil {
		return nil, apperr.NotFound("курс не найден")
	}
	if err := apply(c); err != nil {
		return nil, err
	}
	if err := s.tx.WithinTx(ctx, func(q db.Querier) error {
		return s.repo.Save(ctx, q, c)
	}); err != nil {
		return nil, err
	}
	return c, nil
}

func (s *Service) Delete(ctx context.Context, id int64) error {
	found, err := s.repo.Delete(ctx, id)
	if errors.Is(err, coursesport.ErrInUse) {
		return apperr.Conflict("на курс есть заказы — удалить его нельзя, архивируйте")
	}
	if err != nil {
		return err
	}
	if !found {
		return apperr.NotFound("курс не найден")
	}
	return nil
}
