// Package port — интерфейсы, которые нужны application-слою users. Листовой
// модуль — портов на чужие модули нет.
package port

import (
	"context"
	"errors"
	"time"

	usersdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/users/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
)

// ErrEmailExists — email (логин платформы) уже занят другим пользователем.
var ErrEmailExists = errors.New("пользователь с такой почтой уже существует")

// ErrNicknameExists — ник (второй логин) уже занят, без учёта регистра.
var ErrNicknameExists = errors.New("никнейм уже занят")

// ErrHasDependents — пользователя нельзя удалить, пока за ним числится то, что
// не удаляется каскадом (поток, которым он владеет).
var ErrHasDependents = errors.New("за пользователем числятся потоки")

// Порядки списка пользователей админа (AdminFilter.Sort).
const (
	SortCreated  = "created"   // новые сверху (по умолчанию)
	SortNickname = "nickname"  // по нику
	SortLastSeen = "last_seen" // недавно заходившие сверху
)

// Статусы-фильтры списка пользователей админа (AdminFilter.Status).
const (
	StatusBlocked    = "blocked"    // заблокированные
	StatusUnverified = "unverified" // почта не подтверждена
	StatusInactive   = "inactive"   // ни разу не заходили или не заходили 30 дней
)

// AdminFilter — отбор страницы пользователей админа. Q — подстрока ника,
// почты, имени или фамилии без учёта регистра.
type AdminFilter struct {
	Q, Role, Status, Sort string
	Limit, Offset         int
}

// Repository — порт хранения агрегата User.
type Repository interface {
	Save(ctx context.Context, q db.Querier, u *usersdomain.User) error
	SetPasswordHash(ctx context.Context, userID int64, passwordHash string) error
	SetRole(ctx context.Context, q db.Querier, userID int64, role string) error
	// SetBlocked — блокировка/разблокировка (at nil — снять).
	SetBlocked(ctx context.Context, q db.Querier, userID int64, at *time.Time, reason string) error
	// ListAdmin — страница пользователей для админа (поиск, фильтры, порядок) и общее число по фильтру.
	ListAdmin(ctx context.Context, f AdminFilter) ([]usersdomain.AdminItem, int, error)
	MarkEmailVerified(ctx context.Context, q db.Querier, userID int64) error
	// SetEmail — смена почты после подтверждения: новая почта сразу считается
	// подтверждённой (ссылка пришла на неё). Занятая — ErrEmailExists.
	SetEmail(ctx context.Context, q db.Querier, userID int64, email string) error
	// Delete — удаляет пользователя со всем, что на нём держится каскадом (см.
	// миграции). Не отпускает FK без каскада (поток, которым владеет) —
	// ErrHasDependents.
	Delete(ctx context.Context, q db.Querier, userID int64) error
	// CountByRole — сколько пользователей с ролью (защита «последнего админа»).
	CountByRole(ctx context.Context, role string) (int, error)
	FindByID(ctx context.Context, id int64) (*usersdomain.User, error)
	FindByIDs(ctx context.Context, ids []int64) ([]*usersdomain.User, error)
	FindByEmail(ctx context.Context, email string) (*usersdomain.User, error)
	FindByNickname(ctx context.Context, nickname string) (*usersdomain.User, error)
	// Search — поиск для админских пикеров (владелец потока, участник), см.
	// adapters/out/postgres/search.go.
	Search(ctx context.Context, q, role string, limit int) ([]*usersdomain.User, error)
	// SearchByNickname — поиск только по нику (пикер преподавателя, без email).
	SearchByNickname(ctx context.Context, q, role string, limit int) ([]*usersdomain.User, error)

	// Touch и FindLastSeenAt — вне агрегата User намеренно: last_seen_at
	// не влияет ни на один инвариант User, это чисто техническое поле для
	// колонки "внимание" в ростере группы, тянуть его через Hydrate/Save
	// всего агрегата ради этого незачем.
	Touch(ctx context.Context, userID int64) error
	FindLastSeenAt(ctx context.Context, userID int64) (*time.Time, error)
	// FindLastSeenAtBatch — то же для набора пользователей одним запросом;
	// кто ни разу не заходил (или не найден), в карте отсутствует.
	FindLastSeenAtBatch(ctx context.Context, userIDs []int64) (map[int64]time.Time, error)

	// SetAvatar и FindAvatar — тоже вне агрегата: код аватара-конструктора
	// (internal/avatar) не участвует ни в одном инварианте User.
	SetAvatar(ctx context.Context, userID int64, code string) error
	FindAvatar(ctx context.Context, userID int64) (code string, found bool, err error)
}
