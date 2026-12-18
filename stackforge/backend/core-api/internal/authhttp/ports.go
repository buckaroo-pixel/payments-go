// Package authhttp — HTTP-адаптер контекста аутентификации
// (register/login/refresh/logout/forgot-password/reset-password,
// смена пароля из профиля, подтверждение почты). Отдельный
// от internal/auth пакет, а не auth/http.go: auth.Service используется и
// как порт users/http.go (auth.CurrentUserID) — если бы этот HTTP-адаптер
// жил в самом пакете auth и импортировал users, получился бы цикл
// users → auth → users.
package authhttp

import (
	"context"

	usersdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/users/domain"
)

// UsersCommand и UsersQuery — узкие порты: этому адаптеру нужны ровно эти
// операции, не весь публичный контракт users. Раздельные интерфейсы,
// а не один смешанный — Create/SetPassword мутируют (целятся в
// users/application/command), GetByID/GetByEmail только читают (целятся в
// users/application/query).
type UsersCommand interface {
	Create(ctx context.Context, email, passwordHash, role, nickname, firstName, lastName string) (*usersdomain.User, error)
	SetPassword(ctx context.Context, userID int64, newPasswordHash string) error
	// Touch — момент логина/рефреша (см. RegisterRoutes, handleLogin/
	// handleRefresh); best-effort, ошибку не пробрасываем — отметка о
	// последней активности не должна ронять сам вход.
	Touch(ctx context.Context, userID int64) error
	// ChangePassword — смена из профиля со сверкой текущего пароля.
	ChangePassword(ctx context.Context, userID int64, current, next string) error
	// VerifyEmail — отметка «почта подтверждена» по ссылке из письма.
	VerifyEmail(ctx context.Context, userID int64) error
	// ConfirmPassword — сверка пароля перед чувствительным действием.
	ConfirmPassword(ctx context.Context, userID int64, password string) error
	// ChangeEmail — запись новой почты после подтверждения ссылкой.
	ChangeEmail(ctx context.Context, userID int64, newEmail string) error
	// DeleteAccount — удаление аккаунта по паролю.
	DeleteAccount(ctx context.Context, userID int64, password string) error
}

type UsersQuery interface {
	GetByID(ctx context.Context, id int64) (*usersdomain.User, error)
	GetByEmail(ctx context.Context, email string) (*usersdomain.User, error)
	// GetByLogin — вход по email или нику (см. users query.GetByLogin).
	GetByLogin(ctx context.Context, login string) (*usersdomain.User, error)
}
