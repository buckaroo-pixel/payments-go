// Package query — операции rank: Get (кю по очкам додзё) и Dan (дан по
// переданному рейтингу дуэлей) — обе чтение без мутаций, ранг вычисляется,
// не хранится.
package query

import (
	"context"

	rankport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/rank/application/port"
	rankdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/rank/domain"
)

type Service struct {
	submissions rankport.DojoPointsReader
}

func NewService(submissions rankport.DojoPointsReader) *Service {
	return &Service{submissions: submissions}
}

// Get — ранг пользователя по фактическому числу пройденных задач. Ничего
// не хранит и не кэширует: на масштабе MVP пересчитать дешевле, чем
// поддерживать согласованность отдельного счётчика.
func (s *Service) Get(ctx context.Context, userID int64) (rankdomain.Rank, error) {
	points, err := s.submissions.DojoPoints(ctx, userID)
	if err != nil {
		return rankdomain.Rank{}, err
	}
	return rankdomain.ForPoints(points), nil
}

// Dan — дан по рейтингу дуэлей; rank не знает про duels (см.
// platform/composition/bridge) и не ходит за рейтингом сам — тот приходит
// уже посчитанным, как параметр. ok=false, если рейтинг ещё ниже 1-го дана.
func (s *Service) Dan(rating int) (rankdomain.Dan, bool) {
	return rankdomain.DanForRating(rating)
}
