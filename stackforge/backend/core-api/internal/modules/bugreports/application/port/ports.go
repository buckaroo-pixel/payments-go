// Package port — интерфейсы application-слоя bugreports.
package port

import (
	"context"
	"time"

	bugreportsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/bugreports/domain"
)

type Repository interface {
	// SaveNew сохраняет репорт, если у автора нет такого же после since
	// (двойной клик, повтор после обрыва сети); возвращает сохранённый или
	// уже существовавший. Проверка и вставка — под блокировкой по автору.
	SaveNew(ctx context.Context, r *bugreportsdomain.BugReport, since time.Time) (*bugreportsdomain.BugReport, error)
	FindByID(ctx context.Context, id int64) (*bugreportsdomain.BugReport, error)
	SaveState(ctx context.Context, r *bugreportsdomain.BugReport) error
	// List — страница репортов, свежие сверху (курсор — id последнего на
	// предыдущей странице, 0 — с начала), и их число по фильтру; state пустой — все.
	List(ctx context.Context, state string, limit int, cursor int64) ([]bugreportsdomain.Item, int, error)
}
