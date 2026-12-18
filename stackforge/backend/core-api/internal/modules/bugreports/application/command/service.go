// Package command — отправка баг-репорта и смена его статуса.
package command

import (
	"context"
	"time"

	bugreportsport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/bugreports/application/port"
	bugreportsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/bugreports/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
)

// duplicateWindow — за какое время такой же текст от того же автора
// считается повтором отправки, а не новым репортом.
const duplicateWindow = 10 * time.Minute

type Service struct {
	repo bugreportsport.Repository
}

func NewService(repo bugreportsport.Repository) *Service {
	return &Service{repo: repo}
}

func (s *Service) Create(ctx context.Context, userID int64, body, pagePath, userAgent string) (*bugreportsdomain.BugReport, error) {
	r, err := bugreportsdomain.NewBugReport(userID, body, pagePath, userAgent)
	if err != nil {
		return nil, err
	}
	return s.repo.SaveNew(ctx, r, time.Now().Add(-duplicateWindow))
}

func (s *Service) SetState(ctx context.Context, id int64, state string) (*bugreportsdomain.BugReport, error) {
	r, err := s.repo.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if r == nil {
		return nil, apperr.NotFound("баг-репорт не найден")
	}
	if err := r.SetState(state); err != nil {
		return nil, err
	}
	if err := s.repo.SaveState(ctx, r); err != nil {
		return nil, err
	}
	return r, nil
}
