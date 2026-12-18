// Package consumer — подписки invites на доменные события: автопогашение
// приглашения при регистрации приглашённого email, и письмо со ссылкой на
// редим для именных приглашений.
package consumer

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"

	"github.com/jackc/pgx/v5/pgxpool"

	invitescommand "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/invites/application/command"
	invitesport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/invites/application/port"
	invitesdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/invites/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/broker"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/mailer"
)

// SubscribeAll подписывает модуль на события, которые ему нужны — две
// отдельные durable-очереди (не одна на оба routing key), у подписок разная
// содержательная логика и разная стоимость (первая — обычный INSERT,
// вторая — сетевой вызов SMTP).
func SubscribeAll(ctx context.Context, br *broker.Broker, pool *pgxpool.Pool, cmd *invitescommand.Service, coursesReader invitesport.CourseReader, mailerClient mailer.Mailer, webPublicURL string) error {
	if err := subscribeAutoRedeem(ctx, br, pool, cmd); err != nil {
		return err
	}
	return subscribeInviteEmails(ctx, br, pool, coursesReader, mailerClient, webPublicURL)
}

// subscribeAutoRedeem — если email только что зарегистрировавшегося
// пользователя заранее пригласили на курс, погашает эти приглашения и
// записывает на курсы сразу, не дожидаясь перехода по ссылке из письма.
func subscribeAutoRedeem(ctx context.Context, br *broker.Broker, pool *pgxpool.Pool, cmd *invitescommand.Service) error {
	return broker.Subscribe(ctx, br, pool, "core-api.invites-auto-redeem", []string{UserRegisteredEvent}, "invites-auto-redeem",
		func(ctx context.Context, e broker.Envelope) error {
			var ev UserRegistered
			if err := json.Unmarshal(e.Payload, &ev); err != nil {
				return err
			}
			return cmd.RedeemPendingForEmail(ctx, ev.UserID, ev.Email)
		})
}

// subscribeInviteEmails — единственный сегодняшний потребитель писем.
// ErrNotConfigured — не повод ретраить (SMTP_HOST пуст не станет
// заполненным между попытками) и не повод падать: сообщение логируется и
// подтверждается (handler возвращает nil), чтобы не копить бессмысленные
// ретраи/dead-letter на каждое приглашение до тех пор, пока SMTP реально не
// подключат. Любая другая ошибка Send — настоящая, возвращается наружу,
// чтобы Subscribe её отретраил.
func subscribeInviteEmails(ctx context.Context, br *broker.Broker, pool *pgxpool.Pool, coursesReader invitesport.CourseReader, mailerClient mailer.Mailer, webPublicURL string) error {
	return broker.Subscribe(ctx, br, pool, "core-api.invite-emails", []string{invitesdomain.Created{}.Name()}, "invite-emails", func(ctx context.Context, e broker.Envelope) error {
		var ev invitesdomain.Created
		if err := json.Unmarshal(e.Payload, &ev); err != nil {
			return err
		}
		if ev.Email == nil {
			return nil
		}

		course, err := coursesReader.Get(ctx, ev.CourseID)
		if err != nil {
			return err
		}

		link := fmt.Sprintf("%s/invite/%s", webPublicURL, ev.Token)
		subject, msg := mailer.CourseInvite(course.Title, link)

		if err := mailerClient.Send(ctx, *ev.Email, subject, msg); err != nil {
			if errors.Is(err, mailer.ErrNotConfigured) {
				log.Printf("SMTP не настроен — письмо с приглашением на курс %d (%s) не отправлено", ev.CourseID, *ev.Email)
				return nil
			}
			return err
		}
		return nil
	})
}
