// Package command — единственная мутирующая операция leaderboard:
// RecordProgress, вызывается подписчиком на enrollment.ProgressUpdated (см.
// adapters/in/consumer) — сам leaderboard прогресс не считает, только
// проецирует уже посчитанный.
package command

import (
	"context"
	"time"

	leaderboardport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/leaderboard/application/port"
)

type Service struct {
	repo leaderboardport.Repository
}

func NewService(repo leaderboardport.Repository) *Service {
	return &Service{repo: repo}
}

// RemoveUser — реакция на удаление аккаунта; повтор безопасен (удалять нечего).
func (s *Service) RemoveUser(ctx context.Context, userID int64) error {
	return s.repo.RemoveUser(ctx, userID)
}

// RecordProgress — повтор и переупорядочивание событий безопасны: пишется
// абсолютное значение, и только не старше уже записанного (см. SetScore).
func (s *Service) RecordProgress(ctx context.Context, courseID, userID int64, progress int, at time.Time) error {
	return s.repo.SetScore(ctx, courseID, userID, progress, at)
}
