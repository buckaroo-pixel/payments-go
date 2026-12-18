// Package port — интерфейсы, которые нужны application-слою courserequests.
package port

import (
	"context"
	"time"

	crdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/courserequests/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
)

// ErrConcurrentChange — заявку перевели параллельно (взял другой админ,
// закрыли) между чтением и записью; переход не применён.
var ErrConcurrentChange = apperr.Conflict("заявку только что изменили — обновите страницу")

type Repository interface {
	// Save — без id вставляет, иначе переводит заявку только из
	// PersistedState (ErrConcurrentChange, если её уже перевели).
	Save(ctx context.Context, q db.Querier, r *crdomain.CourseRequest) error
	// FindDuplicate — в транзакции q берёт блокировку по (автор, поток) и
	// ищет такую же заявку (тот же текст) не старше since: двойная отправка
	// формы не даёт второй заявки. nil — дубля нет.
	FindDuplicate(ctx context.Context, q db.Querier, r *crdomain.CourseRequest, since time.Time) (*crdomain.CourseRequest, error)
	FindByID(ctx context.Context, id int64) (*crdomain.CourseRequest, error)
	// List — страница заявок, свежие сверху (id DESC, курсор — id последней
	// на предыдущей странице, 0 — с начала), и их общее число по фильтру.
	// state пустой: все; groupID 0: по всем потокам.
	List(ctx context.Context, state crdomain.State, groupID int64, limit int, cursor int64) ([]*crdomain.CourseRequest, int, error)
}

// Group — то, что модуль знает о потоке: чей он и на каком курсе.
type Group struct {
	ID       int64
	Name     string
	CourseID int64
	OwnerID  int64
}

type GroupReader interface {
	Get(ctx context.Context, id int64) (*Group, error)
}

type CourseReader interface {
	Title(ctx context.Context, id int64) (string, error)
}

type UserReader interface {
	Nickname(ctx context.Context, id int64) (string, error)
}
