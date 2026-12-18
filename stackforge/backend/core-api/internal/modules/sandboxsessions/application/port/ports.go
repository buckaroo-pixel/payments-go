// Package port — интерфейсы, которые нужны application-слою sandboxsessions.
package port

import (
	"context"

	sandboxsessionsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/sandboxsessions/domain"
)

// Repository — порт хранения активных сессий песочниц. Одна сессия на
// пару (task, user), см. миграцию уникального индекса.
type Repository interface {
	// Save — inserted=false, если у пары (студент, задача) сессия уже есть
	// (параллельный Start успел раньше, UNIQUE (task_id, user_id)).
	Save(ctx context.Context, s *sandboxsessionsdomain.Session) (inserted bool, err error)
	FindByUserAndTask(ctx context.Context, userID, taskID int64) (*sandboxsessionsdomain.Session, error)
	// ListByUser — все живые сессии студента (по всем задачам).
	ListByUser(ctx context.Context, userID int64) ([]*sandboxsessionsdomain.Session, error)
	// DeleteSession — удаляет сессию пары, только если она всё ещё указывает
	// на sandboxID: чужую, только что созданную параллельным Start, не трогает.
	DeleteSession(ctx context.Context, userID, taskID int64, sandboxID string) error
}

// Task — то, что sandboxsessions знает о задаче: применима ли к ней песочница
// и свой TTL. Собственный тип модуля (см. platform/composition/bridge).
type Task struct {
	// HasCheckMode — у задачи ssh_sandbox режим проверки задан, у code_judge — нет.
	HasCheckMode      bool
	SandboxTTLMinutes *int
}

// TaskReader — узкий порт: sandboxsessions проверяет, что задача существует
// и относится к ssh_sandbox, и знает её TTL, но не зависит от tasks целиком.
type TaskReader interface {
	Get(ctx context.Context, id int64) (*Task, error)
}
