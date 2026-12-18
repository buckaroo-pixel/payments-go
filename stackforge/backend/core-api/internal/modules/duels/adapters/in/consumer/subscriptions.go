// Package consumer — подписка duels на доменные события.
package consumer

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5/pgxpool"

	duelscommand "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/duels/application/command"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/broker"
)

// SubscribeAll подписывает модуль на события, которые ему нужны. Дуэли
// узнают о победе в гонке через это же событие — submissions ничего не
// знает про duels, зависимость только в одну сторону.
func SubscribeAll(ctx context.Context, br *broker.Broker, pool *pgxpool.Pool, cmd *duelscommand.Service) error {
	return broker.Subscribe(ctx, br, pool, "core-api.duels", []string{GradedEvent}, "duels",
		func(ctx context.Context, e broker.Envelope) error {
			var ev Graded
			if err := json.Unmarshal(e.Payload, &ev); err != nil {
				return err
			}
			// Пробный "Запустить тесты" во время гонки не выигрывает дуэль и
			// не двигает Эло — только настоящая сдача (см. submissions, Graded).
			if ev.DryRun {
				return nil
			}
			return cmd.HandleGradedSubmission(ctx, ev.UserID, ev.TaskID, ev.Passed)
		})
}
