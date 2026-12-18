// Package port — интерфейсы, которые нужны application-слою lessons.
package port

import (
	"context"
	"errors"

	lessonsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/lessons/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
)

// ErrOrderMismatch — присланный порядок не совпадает с составом уроков курса
// (урок добавили или удалили параллельно): порядок не применён.
var ErrOrderMismatch = errors.New("состав уроков курса изменился")

// Repository — порт хранения агрегата Lesson.
type Repository interface {
	Save(ctx context.Context, q db.Querier, l *lessonsdomain.Lesson) error
	FindByID(ctx context.Context, id int64) (*lessonsdomain.Lesson, error)
	ListByCourse(ctx context.Context, courseID int64) ([]*lessonsdomain.Lesson, error)
	// CountByCourses — число уроков каждого курса одним запросом (экран
	// «Курсы»); курса без уроков в карте нет.
	// includeDrafts=false считает только опубликованные уроки.
	CountByCourses(ctx context.Context, courseIDs []int64, includeDrafts bool) (map[int64]int, error)
	// ListHiddenIDsByCourses — id уроков-черновиков каждого курса из набора;
	// курса без черновиков в карте нет. Нужен тем, кто считает и показывает
	// задачи курса (прогресс, оглавление, поиск), чтобы не учитывать задачи
	// скрытых уроков.
	ListHiddenIDsByCourses(ctx context.Context, courseIDs []int64) (map[int64][]int64, error)
	// ListAllHiddenIDs — id всех уроков-черновиков платформы (поиск задач).
	ListAllHiddenIDs(ctx context.Context) ([]int64, error)
	// ListOutlinesByCourses — оглавление ОПУБЛИКОВАННЫХ уроков (id и заголовок, без теории) каждого
	// курса из набора в порядке прохождения, одним запросом; курса без
	// уроков в карте нет.
	ListOutlinesByCourses(ctx context.Context, courseIDs []int64) (map[int64][]lessonsdomain.Outline, error)
	// Reorder расставляет position уроков курса по порядку lessonIDs (1..N)
	// одним UPDATE под блокировкой строк курса. lessonIDs обязан быть ровно
	// составом уроков курса, иначе ErrOrderMismatch и ничего не меняется.
	Reorder(ctx context.Context, q db.Querier, courseID int64, lessonIDs []int64) error
	Delete(ctx context.Context, id int64) (bool, error)

	// --- разделы курса ---

	SaveModule(ctx context.Context, q db.Querier, m *lessonsdomain.Module) error
	FindModule(ctx context.Context, id int64) (*lessonsdomain.Module, error)
	ListModulesByCourse(ctx context.Context, courseID int64) ([]*lessonsdomain.Module, error)
	// DeleteModule удаляет раздел; его уроки остаются в курсе без раздела.
	DeleteModule(ctx context.Context, id int64) (bool, error)
	// ApplyStructure задаёт структуру курса целиком под блокировкой строк
	// уроков и разделов: порядок уроков (1..N), раздел каждого урока и порядок
	// разделов. placements — ровно уроки курса, moduleOrder — ровно его
	// разделы, раздел урока — из этих разделов; иначе ErrOrderMismatch и
	// ничего не меняется.
	ApplyStructure(ctx context.Context, q db.Querier, courseID int64, placements []lessonsdomain.Placement, moduleOrder []int64) error
}

// Course — то, что lessons знает о курсе: только факт существования. Собственный тип
// модуля, чужой доменный тип сюда не протекает (см. platform/composition/bridge).
type Course struct {
	ID int64
}

// CourseReader — узкий порт на courses: lessons живёт только внутри курса,
// нужно знать, что курс существует.
type CourseReader interface {
	Get(ctx context.Context, id int64) (*Course, error)
}
