// Package port — интерфейсы, которые нужны application-слою courses:
// порт хранения и доменные ошибки, которые адаптер обязан транслировать в
// свои технические ошибки (у courses нет соседей — листовой модуль,
// портов на чужие модули нет).
package port

import (
	"context"
	"errors"

	coursesdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/courses/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
)

// ErrSlugExists — курс с таким slug уже существует. Объявлена на уровне
// порта (не в domain и не в adapters/out/postgres), чтобы command мог
// проверить errors.Is без импорта конкретного адаптера хранения.
var ErrSlugExists = errors.New("курс с таким slug уже существует")

// ErrInUse — курс нельзя удалить: на него есть заказы (платёжные записи не
// удаляются вместе с курсом).
var ErrInUse = errors.New("на курс есть заказы")

// ErrConcurrentChange — состояние курса поменял параллельный запрос между
// чтением и записью: переход не применён (см. coursesdomain, persistedState).
var ErrConcurrentChange = apperr.Conflict("курс только что изменили — обновите страницу")

// ContentGuard — проверка содержимого курса, которое courses не видит: у
// платформенного курса нет преподавателя, поэтому ручной проверки в нём быть не
// может (реализует мост к tasks; nil — без проверки).
type ContentGuard interface {
	// ManualCheckTasks — сколько задач курса проверяются вручную.
	ManualCheckTasks(ctx context.Context, courseID int64) (int, error)
}

// Repository — порт хранения агрегата Course.
type Repository interface {
	Save(ctx context.Context, q db.Querier, c *coursesdomain.Course) error
	FindByID(ctx context.Context, id int64) (*coursesdomain.Course, error)
	List(ctx context.Context) ([]*coursesdomain.Course, error)
	Search(ctx context.Context, q string, includeDrafts bool, limit int) ([]*coursesdomain.Course, error)
	ListDraftIDs(ctx context.Context) ([]int64, error)
	Delete(ctx context.Context, id int64) (bool, error)
}
