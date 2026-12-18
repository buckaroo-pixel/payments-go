// Package port — интерфейсы, которые нужны application-слою leaderboard.
package port

import (
	"context"
	"time"

	"github.com/redis/go-redis/v9"
)

// Repository — порт хранения проекции лидерборда (Redis ZSET, не Postgres —
// источник истины прогресса остаётся в core.enrollments).
type Repository interface {
	// SetScore — абсолютный прогресс участника на момент at (время
	// события); более старое значение, пришедшее позже нового, не пишется.
	SetScore(ctx context.Context, courseID, userID int64, progress int, at time.Time) error
	// RemoveUser убирает участника из всех курсовых лидербордов (удаление
	// аккаунта): в Postgres его записи уже исчезли каскадом, проекция в Redis
	// иначе осталась бы безымянной строкой.
	RemoveUser(ctx context.Context, userID int64) error
	Top(ctx context.Context, courseID int64, limit int64) ([]redis.Z, error)
}

// Course — то, что leaderboard знает о курсе: только факт существования. Собственный тип
// модуля, чужой доменный тип сюда не протекает (см. platform/composition/bridge).
type Course struct {
	ID int64
}

type CourseReader interface {
	Get(ctx context.Context, id int64) (*Course, error)
}

// User — то, что leaderboard знает о пользователе: почта и отображаемое имя. Собственный тип
// модуля, чужой доменный тип сюда не протекает (см. platform/composition/bridge).
// Отсутствующий пользователь — nil без ошибки.
type User struct {
	Nickname    string
	DisplayName string
}

type UserReader interface {
	GetByID(ctx context.Context, id int64) (*User, error)
}
