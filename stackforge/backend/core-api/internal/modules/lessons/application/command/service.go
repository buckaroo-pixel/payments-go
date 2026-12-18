// Package command — операции lessons, которые мутируют состояние
// (Create/Update/Delete).
package command

import (
	"context"
	"errors"

	lessonsport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/lessons/application/port"
	lessonsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/lessons/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
)

type Service struct {
	repo      lessonsport.Repository
	tx        db.Transactor
	publisher lessonsport.EventPublisher
	courses   lessonsport.CourseReader
}

func NewService(repo lessonsport.Repository, tx db.Transactor, publisher lessonsport.EventPublisher, coursesReader lessonsport.CourseReader) *Service {
	return &Service{repo: repo, tx: tx, publisher: publisher, courses: coursesReader}
}

func (s *Service) Create(ctx context.Context, courseID int64, d lessonsdomain.Draft) (*lessonsdomain.Lesson, error) {
	if _, err := s.courses.Get(ctx, courseID); err != nil {
		return nil, err
	}

	l, err := lessonsdomain.NewLesson(courseID, d)
	if err != nil {
		return nil, err
	}
	if d.ModuleID != nil {
		if _, err := s.courseModule(ctx, courseID, *d.ModuleID); err != nil {
			return nil, err
		}
	}

	if err := s.tx.WithinTx(ctx, func(q db.Querier) error {
		if err := s.repo.Save(ctx, q, l); err != nil {
			return err
		}
		return s.publisher.Publish(ctx, q, lessonsdomain.Created{LessonID: l.ID(), CourseID: courseID, Slug: l.Slug().String()})
	}); err != nil {
		if errors.Is(err, lessonsdomain.ErrSlugExists) {
			return nil, apperr.Conflict(err.Error())
		}
		return nil, err
	}

	return l, nil
}

func (s *Service) Update(ctx context.Context, id int64, d lessonsdomain.Draft) (*lessonsdomain.Lesson, error) {
	l, err := s.repo.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if l == nil {
		return nil, apperr.NotFound("урок не найден")
	}
	if err := l.Rename(d); err != nil {
		return nil, err
	}
	if err := s.tx.WithinTx(ctx, func(q db.Querier) error {
		return s.repo.Save(ctx, q, l)
	}); err != nil {
		return nil, err
	}
	return l, nil
}

// Reorder задаёт порядок уроков курса: lessonIDs — все уроки курса в новом
// порядке. Порядок атомарный и целиком или никак: чужой, повторяющийся или
// пропущенный id — ошибка, параллельное изменение состава — 409.
func (s *Service) Reorder(ctx context.Context, courseID int64, lessonIDs []int64) error {
	if _, err := s.courses.Get(ctx, courseID); err != nil {
		return err
	}
	seen := make(map[int64]struct{}, len(lessonIDs))
	for _, id := range lessonIDs {
		if _, dup := seen[id]; dup {
			return apperr.Invalid("урок указан в порядке дважды")
		}
		seen[id] = struct{}{}
	}
	err := s.tx.WithinTx(ctx, func(q db.Querier) error {
		return s.repo.Reorder(ctx, q, courseID, lessonIDs)
	})
	if errors.Is(err, lessonsport.ErrOrderMismatch) {
		return apperr.Conflict("состав уроков изменился — обновите страницу")
	}
	return err
}

// Publish открывает урок студентам, Unpublish — прячет (см.
// lessonsdomain.State). Повторный вызов — не ошибка.
func (s *Service) Publish(ctx context.Context, id int64) (*lessonsdomain.Lesson, error) {
	return s.setState(ctx, id, (*lessonsdomain.Lesson).Publish)
}

func (s *Service) Unpublish(ctx context.Context, id int64) (*lessonsdomain.Lesson, error) {
	return s.setState(ctx, id, (*lessonsdomain.Lesson).Unpublish)
}

func (s *Service) setState(ctx context.Context, id int64, change func(*lessonsdomain.Lesson)) (*lessonsdomain.Lesson, error) {
	l, err := s.repo.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if l == nil {
		return nil, apperr.NotFound("урок не найден")
	}
	change(l)
	if err := s.tx.WithinTx(ctx, func(q db.Querier) error {
		return s.repo.Save(ctx, q, l)
	}); err != nil {
		return nil, err
	}
	return l, nil
}

func (s *Service) Delete(ctx context.Context, id int64) error {
	found, err := s.repo.Delete(ctx, id)
	if err != nil {
		return err
	}
	if !found {
		return apperr.NotFound("урок не найден")
	}
	return nil
}

// courseModule читает раздел и проверяет, что он принадлежит курсу.
func (s *Service) courseModule(ctx context.Context, courseID, moduleID int64) (*lessonsdomain.Module, error) {
	m, err := s.repo.FindModule(ctx, moduleID)
	if err != nil {
		return nil, err
	}
	if m == nil || m.CourseID() != courseID {
		return nil, apperr.NotFound("раздел не найден")
	}
	return m, nil
}

// CreateModule добавляет раздел в конец списка разделов курса.
func (s *Service) CreateModule(ctx context.Context, courseID int64, title string) (*lessonsdomain.Module, error) {
	if _, err := s.courses.Get(ctx, courseID); err != nil {
		return nil, err
	}
	m, err := lessonsdomain.NewModule(courseID, title)
	if err != nil {
		return nil, err
	}
	if err := s.tx.WithinTx(ctx, func(q db.Querier) error { return s.repo.SaveModule(ctx, q, m) }); err != nil {
		return nil, err
	}
	return m, nil
}

// RenameModule меняет название раздела.
func (s *Service) RenameModule(ctx context.Context, id int64, title string) (*lessonsdomain.Module, error) {
	m, err := s.repo.FindModule(ctx, id)
	if err != nil {
		return nil, err
	}
	if m == nil {
		return nil, apperr.NotFound("раздел не найден")
	}
	if err := m.Rename(title); err != nil {
		return nil, err
	}
	if err := s.tx.WithinTx(ctx, func(q db.Querier) error { return s.repo.SaveModule(ctx, q, m) }); err != nil {
		return nil, err
	}
	return m, nil
}

// DeleteModule удаляет раздел; его уроки остаются в курсе без раздела.
func (s *Service) DeleteModule(ctx context.Context, id int64) error {
	found, err := s.repo.DeleteModule(ctx, id)
	if err != nil {
		return err
	}
	if !found {
		return apperr.NotFound("раздел не найден")
	}
	return nil
}

// ApplyStructure задаёт структуру курса целиком: порядок уроков, раздел
// каждого и порядок разделов (см. port.Repository.ApplyStructure). Повторы
// id — ошибка запроса, расхождение с составом курса (параллельная правка) —
// 409.
func (s *Service) ApplyStructure(ctx context.Context, courseID int64, placements []lessonsdomain.Placement, moduleOrder []int64) error {
	if _, err := s.courses.Get(ctx, courseID); err != nil {
		return err
	}
	seenLessons := make(map[int64]struct{}, len(placements))
	for _, p := range placements {
		if _, dup := seenLessons[p.LessonID]; dup {
			return apperr.Invalid("урок указан в структуре дважды")
		}
		seenLessons[p.LessonID] = struct{}{}
	}
	seenModules := make(map[int64]struct{}, len(moduleOrder))
	for _, id := range moduleOrder {
		if _, dup := seenModules[id]; dup {
			return apperr.Invalid("раздел указан в структуре дважды")
		}
		seenModules[id] = struct{}{}
	}
	err := s.tx.WithinTx(ctx, func(q db.Querier) error {
		return s.repo.ApplyStructure(ctx, q, courseID, placements, moduleOrder)
	})
	if errors.Is(err, lessonsport.ErrOrderMismatch) {
		return apperr.Conflict("состав уроков или разделов изменился — обновите страницу")
	}
	return err
}
