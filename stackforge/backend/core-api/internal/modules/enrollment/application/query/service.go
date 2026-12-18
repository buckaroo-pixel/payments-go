// Package query — операции enrollment, которые только читают
// (ListByUser/ListByCourse). ViewDTO/RosterEntryDTO — не тонкая обёртка над
// агрегатом, а составные read-модели, куда стекаются данные courses/users
// через узкие reader-порты, поэтому они определены на query-стороне, а не
// в adapters/in/http — сборка read-модели это и есть работа query, а не
// просто сериализация.
package query

import (
	"context"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/scope"
	"time"

	enrollmentport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/enrollment/application/port"
	enrollmentdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/enrollment/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
)

type Service struct {
	repo    enrollmentport.Repository
	courses enrollmentport.CourseReader
	users   enrollmentport.UserReader
}

func NewService(repo enrollmentport.Repository, coursesReader enrollmentport.CourseReader, usersReader enrollmentport.UserReader) *Service {
	return &Service{repo: repo, courses: coursesReader, users: usersReader}
}

// ViewDTO — энролл студента вместе с данными курса, для "мои курсы".
type ViewDTO struct {
	ID          int64  `json:"id"`
	CourseID    int64  `json:"course_id"`
	CourseSlug  string `json:"course_slug"`
	CourseTitle string `json:"course_title"`
	CourseType  string `json:"course_type"`
	Progress    int    `json:"progress"`
	// CompletedAt — когда курс пройден (прогресс впервые достиг 100); null — ещё нет.
	CompletedAt *time.Time `json:"completed_at"`
	EnrolledAt  time.Time  `json:"enrolled_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

// Enrolled — записан ли пользователь на курс (гейт содержимого курса).
func (s *Service) Enrolled(ctx context.Context, userID, courseID int64) (bool, error) {
	e, err := s.repo.FindByUserAndCourse(ctx, userID, courseID)
	if err != nil {
		return false, err
	}
	return e != nil, nil
}

// Get — запись пользователя на курс; nil, если не записан.
func (s *Service) Get(ctx context.Context, userID, courseID int64) (*enrollmentdomain.Enrollment, error) {
	return s.repo.FindByUserAndCourse(ctx, userID, courseID)
}

func (s *Service) ListByUser(ctx context.Context, userID int64) ([]ViewDTO, error) {
	list, err := s.repo.ListByUser(ctx, userID)
	if err != nil {
		return nil, err
	}

	views := make([]ViewDTO, len(list))
	for i, e := range list {
		v := ViewDTO{
			ID: e.ID(), CourseID: e.CourseID(), Progress: e.Progress().Int(), CompletedAt: e.CompletedAt(),
			EnrolledAt: e.EnrolledAt(), UpdatedAt: e.UpdatedAt(),
		}
		c, err := s.courses.Get(ctx, e.CourseID())
		if err != nil {
			if !apperr.IsNotFound(err) {
				return nil, err
			}
			// курс удалён после записи — оставляем без названия/типа
		} else {
			v.CourseSlug = c.Slug
			v.CourseTitle = c.Title
			v.CourseType = c.Type
		}
		views[i] = v
	}
	return views, nil
}

// progressPageSize — размер страницы обхода ListByCourse внутри
// ProgressByCourse (не наружу, наружу отдаётся полная карта — см. groups,
// ростеру потока постраничность ни к чему).
const progressPageSize = 200

// ProgressByCourse — прогресс всех записанных на курс, map[userID]progress.
// Сам обходит все страницы ListByCourse — не заводим отдельный
// неограниченный репозиторный метод ради одного вызывающего (groups).
func (s *Service) ProgressByCourse(ctx context.Context, courseID int64) (map[int64]int, error) {
	progress := make(map[int64]int)
	var cursor int64
	for {
		list, total, err := s.repo.ListByCourse(ctx, courseID, scope.Filter{}, progressPageSize, cursor)
		if err != nil {
			return nil, err
		}
		for _, e := range list {
			progress[e.UserID()] = e.Progress().Int()
		}
		if len(list) == 0 || len(progress) >= total {
			break
		}
		cursor = list[len(list)-1].ID()
	}
	return progress, nil
}

// ProgressFor — прогресс записей на набор курсов, суженный до набора
// пользователей, одним запросом (сводка потоков в обзоре мастерской):
// курс → пользователь → процент.
func (s *Service) ProgressFor(ctx context.Context, courseIDs, userIDs []int64) (map[int64]map[int64]int, error) {
	return s.repo.ProgressFor(ctx, courseIDs, userIDs)
}

// CountByCourses — сколько записано на каждый курс (витрина «Курсы»).
func (s *Service) CountByCourses(ctx context.Context, courseIDs []int64) (map[int64]int, error) {
	return s.repo.CountByCourses(ctx, courseIDs)
}

// RosterEntryDTO — студент курса вместе с профилем, для преподавателя.
type RosterEntryDTO struct {
	ID          int64     `json:"id"`
	UserID      int64     `json:"user_id"`
	Email       string    `json:"email"`
	DisplayName string    `json:"display_name"`
	Progress    int       `json:"progress"`
	EnrolledAt  time.Time `json:"enrolled_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// ListByCourse — ростер курса; only сужает до студентов преподавателя (см.
// platform/scope).
func (s *Service) ListByCourse(ctx context.Context, courseID int64, only scope.Filter, limit int, cursor int64) ([]RosterEntryDTO, int, error) {
	if _, err := s.courses.Get(ctx, courseID); err != nil {
		return nil, 0, err
	}

	list, total, err := s.repo.ListByCourse(ctx, courseID, only, limit, cursor)
	if err != nil {
		return nil, 0, err
	}

	roster := make([]RosterEntryDTO, len(list))
	for i, e := range list {
		entry := RosterEntryDTO{
			ID: e.ID(), UserID: e.UserID(), Progress: e.Progress().Int(),
			EnrolledAt: e.EnrolledAt(), UpdatedAt: e.UpdatedAt(),
		}
		u, err := s.users.GetByID(ctx, e.UserID())
		if err != nil {
			return nil, 0, err
		}
		if u != nil {
			entry.Email = u.Email
			entry.DisplayName = u.DisplayName
		}
		roster[i] = entry
	}
	return roster, total, nil
}

// GetByID — запись по id (nil — нет).
func (s *Service) GetByID(ctx context.Context, id int64) (*enrollmentdomain.Enrollment, error) {
	return s.repo.FindByID(ctx, id)
}
