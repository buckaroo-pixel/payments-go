// Package consumer — подписка leaderboard на доменные события.
package consumer

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5/pgxpool"

	leaderboardcommand "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/leaderboard/application/command"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/broker"
)

// SubscribeAll подписывает модуль на события, которые ему нужны. Источник
// истины — прогресс в Postgres (пишет enrollment); Redis ZSET здесь только
// проекция для быстрого чтения топа, наполняется реакцией на уже
// свершившееся событие, а не прямой записью из HTTP.
func SubscribeAll(ctx context.Context, br *broker.Broker, pool *pgxpool.Pool, cmd *leaderboardcommand.Service) error {
	return broker.Subscribe(ctx, br, pool, "core-api.leaderboard", []string{ProgressUpdatedEvent, UserDeletedEvent}, "leaderboard",
		func(ctx context.Context, e broker.Envelope) error {
			if e.Name == UserDeletedEvent {
				var del UserDeleted
				if err := json.Unmarshal(e.Payload, &del); err != nil {
					return err
				}
				return cmd.RemoveUser(ctx, del.UserID)
			}
			var ev ProgressUpdated
			if err := json.Unmarshal(e.Payload, &ev); err != nil {
				return err
			}
			return cmd.RecordProgress(ctx, ev.CourseID, ev.UserID, ev.Progress, ev.UpdatedAt)
		})
}
