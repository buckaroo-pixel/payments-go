package bridge

import (
	"context"
	"time"

	commentshttp "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/comments/adapters/in/http"
	duelshttp "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/duels/adapters/in/http"
	duelsport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/duels/application/port"
	enrollmentport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/enrollment/application/port"
	invitesport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/invites/application/port"
	leaderboardport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/leaderboard/application/port"
	notificationsport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/notifications/application/port"
	profileport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/profile/application/port"
	usersquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/users/application/query"
	usersdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/users/domain"
)

// UserReader адаптирует users.query к порту UserReader потребителя: T —
// локальный тип пользователя потребителя. Отсутствующий пользователь
// (nil без ошибки) остаётся nil.
type UserReader[T any] struct {
	q    *usersquery.Service
	conv func(*usersdomain.User) T
}

// Users строит мост пользователей для потребителя с локальным типом T.
func Users[T any](q *usersquery.Service, conv func(*usersdomain.User) T) *UserReader[T] {
	return &UserReader[T]{q: q, conv: conv}
}

func (r *UserReader[T]) wrap(u *usersdomain.User, err error) (*T, error) {
	if err != nil || u == nil {
		return nil, err
	}
	v := r.conv(u)
	return &v, nil
}

func (r *UserReader[T]) GetByID(ctx context.Context, id int64) (*T, error) {
	u, err := r.q.GetByID(ctx, id)
	return r.wrap(u, err)
}

func (r *UserReader[T]) GetByEmail(ctx context.Context, email string) (*T, error) {
	u, err := r.q.GetByEmail(ctx, email)
	return r.wrap(u, err)
}

func (r *UserReader[T]) GetByNickname(ctx context.Context, nickname string) (*T, error) {
	u, err := r.q.GetByNickname(ctx, nickname)
	return r.wrap(u, err)
}

func EnrollmentUser(u *usersdomain.User) enrollmentport.User {
	return enrollmentport.User{Email: u.Email(), DisplayName: u.DisplayName()}
}

func LeaderboardUser(u *usersdomain.User) leaderboardport.User {
	return leaderboardport.User{Nickname: u.Nickname(), DisplayName: u.DisplayName()}
}

func InvitesUser(u *usersdomain.User) invitesport.User { return invitesport.User{ID: u.ID()} }

func DuelsUser(u *usersdomain.User) duelsport.User { return duelsport.User{ID: u.ID()} }

func NotificationsUser(u *usersdomain.User) notificationsport.User {
	return notificationsport.User{DisplayName: u.DisplayName(), Email: u.Email(), EmailVerified: u.EmailVerified()}
}

func CommentsHTTPUser(u *usersdomain.User) commentshttp.User {
	return commentshttp.User{DisplayName: u.DisplayName(), Nickname: u.Nickname()}
}

func DuelsHTTPUser(u *usersdomain.User) duelshttp.User {
	return duelshttp.User{DisplayName: u.DisplayName(), Nickname: u.Nickname()}
}

func ProfileUser(u *usersdomain.User) profileport.User {
	return profileport.User{
		ID: u.ID(), Email: u.Email(), EmailVerified: u.EmailVerified(), Role: u.Role(),
		Nickname: u.Nickname(), FirstName: u.FirstName(), LastName: u.LastName(),
		DisplayName: u.DisplayName(), Bio: u.Bio(), NicknameChangeableAt: u.NicknameChangeableAt(time.Now()),
		CreatedAt: u.CreatedAt(), UpdatedAt: u.UpdatedAt(),
	}
}
