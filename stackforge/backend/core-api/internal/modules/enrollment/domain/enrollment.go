// Package domain — агрегат Enrollment, связывает user и course, хранит
// прогресс студента. Прогресс — кэш с единственным писателем: его
// пересчитывает сервер на каждый зачтённый сабмит задачи курса
// (submissions → enrollment.RecomputeProgress), вручную его не правят.
package domain

import (
	"time"

	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
)

// Progress — value object: прогресс 0..100, невалидное значение просто
// нельзя создать.
type Progress int

func NewProgress(v int) (Progress, error) {
	if v < 0 || v > 100 {
		return 0, apperr.Invalid("progress должен быть от 0 до 100")
	}
	return Progress(v), nil
}

func (p Progress) Int() int { return int(p) }

// Enrollment — агрегат. Поля приватные, менять — только через методы.
type Enrollment struct {
	id       int64
	userID   int64
	courseID int64
	progress Progress
	// completedAt — когда прогресс впервые достиг 100; не стирается (см. UpdateProgress).
	completedAt *time.Time
	enrolledAt  time.Time
	updatedAt   time.Time
}

func NewEnrollment(userID, courseID int64) *Enrollment {
	return &Enrollment{userID: userID, courseID: courseID}
}

// Hydrate реконструирует Enrollment из уже персистентного состояния
// (SELECT-путь адаптера) — не проверяет инварианты повторно, доверяет БД.
func Hydrate(id, userID, courseID int64, progress Progress, completedAt *time.Time, enrolledAt, updatedAt time.Time) *Enrollment {
	return &Enrollment{
		id: id, userID: userID, courseID: courseID,
		progress: progress, completedAt: completedAt, enrolledAt: enrolledAt, updatedAt: updatedAt,
	}
}

// MarkPersisted — единственный экспортированный мутатор, которым адаптер
// вправе трогать агрегат снаружи пакета: заносит id/таймстемпы, сгенерированные
// БД при INSERT/UPDATE ... RETURNING.
func (e *Enrollment) MarkPersisted(id int64, enrolledAt, updatedAt time.Time) {
	e.id = id
	e.enrolledAt = enrolledAt
	e.updatedAt = updatedAt
}

// UpdateProgress — единственный способ поменять прогресс энролла.
// UpdateProgress — false, если прогресс не изменился (повторное решение уже
// решённой задачи): сохранять и публиковать ProgressUpdated незачем. Первое
// достижение 100 запоминается моментом now (completedAt) — навсегда: позже
// добавленные уроки и задачи снизят процент, но не отзовут уже пройденный курс.
func (e *Enrollment) UpdateProgress(p Progress, now time.Time) bool {
	if e.progress == p {
		return false
	}
	e.progress = p
	if p == 100 && e.completedAt == nil {
		e.completedAt = &now
	}
	return true
}

// CompletedAt — когда курс был пройден; nil — ещё не проходил.
func (e *Enrollment) CompletedAt() *time.Time { return e.completedAt }

func (e *Enrollment) ID() int64             { return e.id }
func (e *Enrollment) UserID() int64         { return e.userID }
func (e *Enrollment) CourseID() int64       { return e.courseID }
func (e *Enrollment) Progress() Progress    { return e.progress }
func (e *Enrollment) EnrolledAt() time.Time { return e.enrolledAt }
func (e *Enrollment) UpdatedAt() time.Time  { return e.updatedAt }

// StudentEnrolled — публикуется при первой записи студента на курс.
type StudentEnrolled struct {
	EnrollmentID int64
	UserID       int64
	CourseID     int64
	EnrolledAt   time.Time
}

func (StudentEnrolled) Name() string { return "enrollment.StudentEnrolled" }

// ProgressUpdated — публикуется при каждом изменении прогресса. Задел на
// будущее: лидерборд (Redis ZSET) будет подписчиком этого события, а не
// частью логики enrollment.
type ProgressUpdated struct {
	EnrollmentID int64
	UserID       int64
	CourseID     int64
	Progress     int
	UpdatedAt    time.Time
}

func (ProgressUpdated) Name() string { return "enrollment.ProgressUpdated" }
