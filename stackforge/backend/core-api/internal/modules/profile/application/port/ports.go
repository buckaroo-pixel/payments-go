// Package port — интерфейсы, которые нужны application-слою profile.
package port

import (
	"context"
	"time"
)

// User — то, что profile знает о пользователе: профиль целиком. Собственный тип
// модуля, чужой доменный тип сюда не протекает (см. platform/composition/bridge).
// Отсутствующий пользователь — nil без ошибки.
type User struct {
	ID            int64
	Email         string
	EmailVerified bool
	Role          string
	Nickname      string
	FirstName     string
	LastName      string
	DisplayName   string
	Bio           string
	// NicknameChangeableAt — когда можно сменить ник; nil — можно сейчас.
	NicknameChangeableAt *time.Time
	CreatedAt            time.Time
	UpdatedAt            time.Time
}

// UserReader — GetByNickname ищет без учёта регистра (публичный профиль
// /profiles/{nickname}); отсутствующий — nil без ошибки.
type UserReader interface {
	GetByID(ctx context.Context, id int64) (*User, error)
	GetByNickname(ctx context.Context, nickname string) (*User, error)
}

// Rank — ранг додзё пользователя. Собственный тип модуля (см.
// platform/composition/bridge).
type Rank struct {
	Kyu           int
	Points        int
	Virtue        string
	NextThreshold int
}

type RankReader interface {
	Get(ctx context.Context, userID int64) (Rank, error)
}

// DuelRatingReader — тонкий порт на duels: рейтинг и счётчик побед/поражений
// одного пользователя (см. platform/composition, duels.Query подходит сюда
// структурно, отдельного моста не заводили).
type DuelRatingReader interface {
	Rating(ctx context.Context, userID int64) (int, error)
	WinsLosses(ctx context.Context, userID int64) (wins int, losses int, err error)
}

// AvatarReader — сохранённый код аватара-конструктора (users): "" — не
// выбирал, found=false — пользователя нет. users.Query подходит структурно.
type AvatarReader interface {
	Avatar(ctx context.Context, userID int64) (code string, found bool, err error)
}

// Dan — дан-ранг пользователя по рейтингу дуэлей (продолжение Rank после
// вершины кю-лестницы). Собственный тип модуля (см. platform/composition/bridge).
type Dan struct {
	Dan           int
	Virtue        string
	NextThreshold int
}

// DanReader — чистое вычисление, не запрос по userID: rank ничего не знает
// про duels, поэтому рейтинг ему передаёт сам profile (см. DuelRatingReader).
type DanReader interface {
	Dan(rating int) (Dan, bool)
}
