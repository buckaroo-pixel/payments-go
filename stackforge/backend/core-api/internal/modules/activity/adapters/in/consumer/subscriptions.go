package consumer

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5/pgxpool"

	activitycommand "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/activity/application/command"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/broker"
)

// SubscribeAll — единственный писатель ленты активности: реагирует на
// submissions.Graded (Passed=true и не пробный запуск → "сдача зачтена", плюс попутно "урок
// закрыт"/"ранг вырос") и duels.Finished ("дуэль сыграна", плюс попутно
// "ранг вырос" у победителя ranked-дуэли). Один consumer — один поток
// обработки, порядок событий одного пользователя сохраняется (см.
// platform/broker, package doc: последовательная доставка).
func SubscribeAll(ctx context.Context, br *broker.Broker, pool *pgxpool.Pool, cmd *activitycommand.Service) error {
	routingKeys := []string{GradedEvent, DuelFinishedEvent}
	return broker.Subscribe(ctx, br, pool, "core-api.activity", routingKeys, "activity", func(ctx context.Context, e broker.Envelope) error {
		switch e.Name {
		case GradedEvent:
			var ev Graded
			if err := json.Unmarshal(e.Payload, &ev); err != nil {
				return err
			}
			if !ev.Passed || ev.DryRun {
				return nil
			}
			return cmd.RecordSubmissionPassed(ctx, ev.UserID, ev.TaskID, ev.SubmissionID)
		case DuelFinishedEvent:
			var ev DuelFinished
			if err := json.Unmarshal(e.Payload, &ev); err != nil {
				return err
			}
			return cmd.RecordDuelFinished(ctx, ev.DuelID, ev.ChallengerID, ev.OpponentID, ev.WinnerID, ev.Mode == "ranked", ev.EloDelta)
		}
		return nil
	})
}
