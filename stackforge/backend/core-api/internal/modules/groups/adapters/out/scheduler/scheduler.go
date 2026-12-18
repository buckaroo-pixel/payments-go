// Package scheduler — исходящий адаптер groups к планировщику отложенных событий
// (internal/platform/scheduler): напоминания по расписанию потока.
package scheduler

import (
	"context"
	"fmt"

	groupsport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/groups/application/port"
	groupsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/groups/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/scheduler"
)

// Adapter реализует groupsport.ReminderScheduler.
type Adapter struct{}

func New() *Adapter { return &Adapter{} }

var _ groupsport.ReminderScheduler = (*Adapter)(nil)

// scope — владелец напоминаний потока: смена расписания отменяет несработавшие целиком.
func scope(groupID int64) string { return fmt.Sprintf("groups:%d", groupID) }

// ReplaceReminders отменяет несработавшие напоминания потока и ставит новые. Ключ
// включает поток, урок, вид и момент из расписания: то же напоминание (расписание
// пересохранили без изменений) не сработает повторно, а перенос срока даёт новый ключ.
func (a *Adapter) ReplaceReminders(ctx context.Context, q db.Querier, groupID int64, reminders []groupsdomain.PlannedReminder) error {
	if err := scheduler.CancelScope(ctx, q, scope(groupID)); err != nil {
		return err
	}
	items := make([]scheduler.Item, len(reminders))
	for i, r := range reminders {
		items[i] = scheduler.Item{
			Scope:   scope(groupID),
			Key:     fmt.Sprintf("groups.reminder:%d:%d:%s:%d", r.Due.GroupID, r.Due.LessonID, r.Due.Kind, r.Due.At.Unix()),
			Name:    r.Due.Name(),
			Payload: r.Due,
			FireAt:  r.FireAt,
		}
	}
	return scheduler.Schedule(ctx, q, items)
}
