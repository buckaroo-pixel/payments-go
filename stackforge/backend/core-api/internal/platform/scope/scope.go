// Package scope — ограничение «каких студентов видит преподаватель» в
// контексте запроса. Преподаватель работает только со студентами своих
// потоков (admin — со всеми): составной слой httpserver считает набор и
// кладёт его в контекст, а репозитории модулей (submissions, enrollment)
// сужают выборку по нему, не зная про потоки.
package scope

import "context"

type ctxKey struct{}

// Filter — ограничение выборки по пользователям. Restrict == false — без
// ограничения (admin, обычные запросы); Restrict == true — только IDs, и пустой
// набор означает «никого», а не «всех».
type Filter struct {
	Restrict bool
	IDs      []int64
}

// Allows — входит ли пользователь в разрешённый набор.
func (f Filter) Allows(userID int64) bool {
	if !f.Restrict {
		return true
	}
	for _, id := range f.IDs {
		if id == userID {
			return true
		}
	}
	return false
}

// With кладёт ограничение в контекст.
func With(ctx context.Context, ids []int64) context.Context {
	return context.WithValue(ctx, ctxKey{}, Filter{Restrict: true, IDs: ids})
}

// From достаёт ограничение; нет в контексте — без ограничения.
func From(ctx context.Context) Filter {
	f, _ := ctx.Value(ctxKey{}).(Filter)
	return f
}

type hiddenTasksKey struct{}

// WithHiddenTasks кладёт в контекст id задач, которые зритель не должен видеть
// (задачи уроков-черновиков, см. platform/hiddentasks): списки задач курса
// выкидывают их, не зная про уроки.
func WithHiddenTasks(ctx context.Context, ids map[int64]bool) context.Context {
	return context.WithValue(ctx, hiddenTasksKey{}, ids)
}

// HiddenTasks — скрытые от зрителя задачи; нет в контексте — пусто.
func HiddenTasks(ctx context.Context) map[int64]bool {
	ids, _ := ctx.Value(hiddenTasksKey{}).(map[int64]bool)
	return ids
}
