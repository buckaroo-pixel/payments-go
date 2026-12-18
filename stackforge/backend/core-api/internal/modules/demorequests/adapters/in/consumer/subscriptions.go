// Package consumer — отправка новых заявок на демо в CRM (worker).
package consumer

import (
	"context"
	"encoding/json"
	"errors"
	"log"

	"github.com/jackc/pgx/v5/pgxpool"

	demorequestscommand "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/demorequests/application/command"
	demorequestsport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/demorequests/application/port"
	demorequestsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/demorequests/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/broker"
)

// SubscribeAll — одна подписка: DemoRequested → CRM. CRM не настроена или
// окончательно отказала — сообщение подтверждается (повтор не поможет,
// ошибка уже записана в заявку и видна админу, он может отправить вручную);
// временная ошибка возвращается — брокер повторит.
func SubscribeAll(ctx context.Context, br *broker.Broker, pool *pgxpool.Pool, cmd *demorequestscommand.Service) error {
	return broker.Subscribe(ctx, br, pool, "core-api.demo-requests-crm", []string{demorequestsdomain.DemoRequested{}.Name()}, "demo-requests-crm",
		func(ctx context.Context, e broker.Envelope) error {
			var ev demorequestsdomain.DemoRequested
			if err := json.Unmarshal(e.Payload, &ev); err != nil {
				return err
			}
			_, err := cmd.SendToCRM(ctx, ev.RequestID)
			switch {
			case errors.Is(err, demorequestsport.ErrCRMNotConfigured):
				log.Printf("заявка на демо %d: CRM не настроена (CRM_URL/CRM_API_KEY), в CRM не отправлена", ev.RequestID)
				return nil
			case errors.Is(err, demorequestsport.ErrCRMRejected):
				log.Printf("заявка на демо %d: %v", ev.RequestID, err)
				return nil
			case errors.Is(err, demorequestsport.ErrCRMSendInProgress):
				// Её прямо сейчас отправляет админ — результат запишет он.
				return nil
			}
			return err
		})
}
