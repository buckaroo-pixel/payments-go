// Package query — операции invites, которые только читают.
package query

import (
	"context"

	invitesport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/invites/application/port"
	invitesdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/invites/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
)

// Фильтры списка приглашений курса (?state=).
const (
	// StatePending — только ждущие (не погашены и не истекли): их
	// преподаватель может отозвать, это рабочая часть экрана. По умолчанию.
	StatePending = "pending"
	// StateAll — вся история, с погашенными и истёкшими.
	StateAll = "all"
)

type Service struct {
	repo invitesport.Repository
}

func NewService(repo invitesport.Repository) *Service {
	return &Service{repo: repo}
}

// ListByCourse — страница приглашений курса для преподавателя/админа,
// свежие сверху, и их общее число по фильтру. Пагинирована: погашенные и
// истёкшие приглашения копятся вечно, поэтому state (пусто = pending) по
// умолчанию их отсекает.
func (s *Service) ListByCourse(ctx context.Context, courseID int64, state string, limit int, cursor int64) ([]*invitesdomain.Invite, int, error) {
	switch state {
	case "", StatePending, StateAll:
	default:
		return nil, 0, apperr.Invalid("неизвестный фильтр приглашений: " + state)
	}
	return s.repo.ListByCourse(ctx, courseID, state != StateAll, limit, cursor)
}

// Get — приглашение по id; нет такого — not found.
func (s *Service) Get(ctx context.Context, id int64) (*invitesdomain.Invite, error) {
	i, err := s.repo.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if i == nil {
		return nil, apperr.NotFound("приглашение не найдено")
	}
	return i, nil
}
