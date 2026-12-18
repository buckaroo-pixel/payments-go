// Package scheduler — исходящий адаптер notifications к планировщику отложенных событий:
// отправка дайджеста ставится на назначенное время.
package scheduler

import (
	"context"
	"fmt"
	"time"

	notificationsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/notifications/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/scheduler"
)

type Adapter struct{}

func New() *Adapter { return &Adapter{} }

// Schedule ставит дайджест пользователя на время at. Ключ — пользователь и момент: на одно
// «утро» событие одно, сколько бы пунктов ни накопилось.
func (Adapter) Schedule(ctx context.Context, q db.Querier, userID int64, at time.Time) error {
	return scheduler.Schedule(ctx, q, []scheduler.Item{{
		Scope:   fmt.Sprintf("notifications:digest:%d", userID),
		Key:     fmt.Sprintf("notifications.digest:%d:%d", userID, at.Unix()),
		Name:    notificationsdomain.DigestDue{}.Name(),
		Payload: notificationsdomain.DigestDue{UserID: userID, At: at},
		FireAt:  at,
	}})
}
