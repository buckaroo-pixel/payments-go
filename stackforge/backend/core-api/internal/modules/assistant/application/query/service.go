// Package query — операции assistant, которые только читают: список
// тредов и история сообщений, обе — своего пользователя.
package query

import (
	"context"

	assistantport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/assistant/application/port"
	assistantdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/assistant/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
)

type Service struct {
	repo        assistantport.Repository
	suggestions assistantport.SuggestionSource
}

func NewService(repo assistantport.Repository, suggestions assistantport.SuggestionSource) *Service {
	return &Service{repo: repo, suggestions: suggestions}
}

// maxSuggestions — потолок числа подсказок за один запрос.
const maxSuggestions = 8

// Suggestions — подсказки-вопросы для пустого экрана: limit обрезается до
// [1, maxSuggestions].
func (s *Service) Suggestions(ctx context.Context, limit int) ([]string, error) {
	if limit < 1 {
		limit = 4
	}
	if limit > maxSuggestions {
		limit = maxSuggestions
	}
	return s.suggestions.RandomSuggestions(ctx, limit)
}

func (s *Service) ListThreads(ctx context.Context, userID int64, limit int, cursor int64) ([]*assistantdomain.Thread, int, error) {
	return s.repo.ListThreadsByUser(ctx, userID, limit, cursor)
}

// GetThread — тред своего пользователя; чужой/несуществующий — "не найден"
// (не Forbidden, см. command.ownedThread).
func (s *Service) GetThread(ctx context.Context, userID, threadID int64) (*assistantdomain.Thread, error) {
	t, err := s.repo.FindThread(ctx, threadID)
	if err != nil {
		return nil, err
	}
	if t == nil || t.UserID() != userID {
		return nil, apperr.NotFound("тред не найден")
	}
	return t, nil
}

func (s *Service) ListMessages(ctx context.Context, userID, threadID int64, limit int, cursor int64) ([]*assistantdomain.Message, int, error) {
	if _, err := s.GetThread(ctx, userID, threadID); err != nil {
		return nil, 0, err
	}
	return s.repo.ListMessagesByThread(ctx, threadID, limit, cursor)
}
