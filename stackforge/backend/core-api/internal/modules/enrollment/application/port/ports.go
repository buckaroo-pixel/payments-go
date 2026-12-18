// Package port — интерфейсы, которые нужны application-слою enrollment.
package port

import (
	"context"
	"errors"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/scope"

	enrollmentdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/enrollment/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
)

// ErrCourseNotFound — попытка записаться на несуществующий курс (по FK).
// command.Service.Enroll обычно перехватывает это раньше, явной проверкой
// через CourseReader, — здесь оставлено как страховка на случай гонки.
var ErrCourseNotFound = errors.New("курс не найден")

// ErrAlreadyEnrolled — запись (user, course) уже есть: параллельный Enroll
// успел раньше (уникальный индекс enrollments).
var ErrAlreadyEnrolled = errors.New("уже записан на курс")

// Repository — порт хранения агрегата Enrollment.
type Repository interface {
	Save(ctx context.Context, q db.Querier, e *enrollmentdomain.Enrollment) error
	FindByUserAndCourse(ctx context.Context, userID, courseID int64) (*enrollmentdomain.Enrollment, error)
	// Delete — снимает запись (false — её не было). Сдачи и прогресс по задачам остаются.
	Delete(ctx context.Context, userID, courseID int64) (bool, error)
	// FindByID — запись по id (nil — нет): по ней проверяется номер сертификата.
	FindByID(ctx context.Context, id int64) (*enrollmentdomain.Enrollment, error)
	ListByUser(ctx context.Context, userID int64) ([]*enrollmentdomain.Enrollment, error)
	ListByCourse(ctx context.Context, courseID int64, only scope.Filter, limit int, cursor int64) ([]*enrollmentdomain.Enrollment, int, error)
	// ProgressFor — прогресс записей на курсы courseIDs только у
	// пользователей userIDs, одним запросом: карта курс → пользователь →
	// процент; кого нет на курсе, в карте курса нет.
	ProgressFor(ctx context.Context, courseIDs, userIDs []int64) (map[int64]map[int64]int, error)
	// CountByCourses — сколько записано на каждый курс, одним запросом.
	CountByCourses(ctx context.Context, courseIDs []int64) (map[int64]int, error)
}

// Course — то, что enrollment знает о курсе: слаг, название и тип. Собственный тип
// модуля, чужой доменный тип сюда не протекает (см. platform/composition/bridge).
type Course struct {
	Slug  string
	Title string
	Type  string
}

// CourseReader и UserReader — узкие read-порты на соседей: enrollment
// зависит от их query.Service (только чтение), а не от их repository и не
// от их таблиц напрямую — при выносе courses/users в отдельный сервис
// меняется только реализация зависимости (на HTTP-клиент), сама логика — нет.
type CourseReader interface {
	Get(ctx context.Context, id int64) (*Course, error)
}

// User — то, что enrollment знает о пользователе: почта и отображаемое имя. Собственный тип
// модуля, чужой доменный тип сюда не протекает (см. platform/composition/bridge).
// Отсутствующий пользователь — nil без ошибки.
type User struct {
	Email       string
	DisplayName string
}

type UserReader interface {
	GetByID(ctx context.Context, id int64) (*User, error)
}
