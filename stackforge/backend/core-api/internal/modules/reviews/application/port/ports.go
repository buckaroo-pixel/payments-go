// Package port — интерфейсы, которые нужны application-слою reviews.
package port

import (
	"context"

	reviewsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/reviews/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
)

// Repository — порт хранения отзывов.
type Repository interface {
	// Upsert создаёт отзыв или правит существующий (ключ — курс и студент).
	Upsert(ctx context.Context, q db.Querier, r *reviewsdomain.Review) error
	Find(ctx context.Context, courseID, userID int64) (*reviewsdomain.Review, error)
	Delete(ctx context.Context, courseID, userID int64) (bool, error)
	// List — страница отзывов курса, новые сверху (keyset по id: cursor — id
	// последнего отзыва прошлой страницы, 0 — с начала), общее число отзывов и
	// признак «дальше есть ещё».
	List(ctx context.Context, courseID int64, limit int, cursor int64) (items []*reviewsdomain.Review, total int, hasMore bool, err error)
	// Summaries — сводка оценок каждого курса из набора одним запросом; курса
	// без отзывов в карте нет.
	Summaries(ctx context.Context, courseIDs []int64) (map[int64]reviewsdomain.Summary, error)
}

// Course — то, что reviews знает о курсе: отзывы бывают только у платформенных.
type Course struct {
	Platform bool
}

type CourseReader interface {
	Get(ctx context.Context, id int64) (*Course, error)
}

// EnrollmentReader — записан ли пользователь на курс и каков его прогресс:
// отзыв оставляют те, кто начал проходить курс.
type EnrollmentReader interface {
	Progress(ctx context.Context, userID, courseID int64) (enrolled bool, progress int, err error)
}

// User — автор отзыва для показа.
type User struct {
	ID        int64
	Nickname  string
	FirstName string
	LastName  string
}

type UserReader interface {
	GetMany(ctx context.Context, ids []int64) ([]*User, error)
}
