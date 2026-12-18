package command

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	usersport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/users/application/port"
	usersdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/users/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
)

// load — общий шаг команд ниже: пользователь обязан существовать.
func (s *Service) load(ctx context.Context, userID int64) (*usersdomain.User, error) {
	u, err := s.repo.FindByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if u == nil {
		return nil, apperr.NotFound("пользователь не найден")
	}
	return u, nil
}

// ChangeRole — админ actorID меняет роль пользователя targetID. Правила
// (допустимые роли, запрет самопонижения) — в агрегате. Новая роль попадает
// в access-токен пользователя при его следующем /auth/refresh (не позже
// 15 минут) — токены не отзываются, см. CLAUDE.md, «Авторизация».
func (s *Service) ChangeRole(ctx context.Context, actorID, targetID int64, role string) (*usersdomain.User, error) {
	u, err := s.load(ctx, targetID)
	if err != nil {
		return nil, err
	}
	if err := u.ChangeRole(role, actorID); err != nil {
		return nil, err
	}
	if err := s.tx.WithinTx(ctx, func(q db.Querier) error {
		return s.repo.SetRole(ctx, q, targetID, u.Role())
	}); err != nil {
		return nil, fmt.Errorf("смена роли пользователя %d: %w", targetID, err)
	}
	return u, nil
}

// Block — админ actorID блокирует аккаунт targetID. Отзыв сессий — забота
// вызывающего (у модуля users нет доступа к хранилищу токенов).
func (s *Service) Block(ctx context.Context, actorID, targetID int64, reason string) (*usersdomain.User, error) {
	u, err := s.load(ctx, targetID)
	if err != nil {
		return nil, err
	}
	if err := u.Block(actorID, reason, time.Now()); err != nil {
		return nil, err
	}
	if err := s.tx.WithinTx(ctx, func(q db.Querier) error {
		return s.repo.SetBlocked(ctx, q, targetID, u.BlockedAt(), u.BlockedReason())
	}); err != nil {
		return nil, fmt.Errorf("блокировка пользователя %d: %w", targetID, err)
	}
	return u, nil
}

// Unblock снимает блокировку; повтор — не ошибка.
func (s *Service) Unblock(ctx context.Context, targetID int64) (*usersdomain.User, error) {
	u, err := s.load(ctx, targetID)
	if err != nil {
		return nil, err
	}
	u.Unblock()
	if err := s.tx.WithinTx(ctx, func(q db.Querier) error {
		return s.repo.SetBlocked(ctx, q, targetID, nil, "")
	}); err != nil {
		return nil, fmt.Errorf("разблокировка пользователя %d: %w", targetID, err)
	}
	return u, nil
}

// ChangePassword — смена пароля из профиля: текущий пароль сверяется
// bcrypt'ом, новый проходит то же правило, что и при регистрации. Отзыв
// refresh-токенов — забота HTTP-адаптера (internal/authhttp), у модуля
// users нет доступа к хранилищу токенов.
func (s *Service) ChangePassword(ctx context.Context, userID int64, current, next string) error {
	u, err := s.load(ctx, userID)
	if err != nil {
		return err
	}
	hash, err := u.ChangePassword(current, next)
	if err != nil {
		return err
	}
	return s.repo.SetPasswordHash(ctx, userID, hash)
}

// VerifyEmail отмечает почту подтверждённой (ссылка из письма, см.
// internal/emailverify). Идемпотентна: уже подтверждённую не пересохраняет.
func (s *Service) VerifyEmail(ctx context.Context, userID int64) error {
	u, err := s.load(ctx, userID)
	if err != nil {
		return err
	}
	if u.EmailVerified() {
		return nil
	}
	u.MarkEmailVerified()
	if err := s.tx.WithinTx(ctx, func(q db.Querier) error {
		return s.repo.MarkEmailVerified(ctx, q, userID)
	}); err != nil {
		return fmt.Errorf("подтверждение почты пользователя %d: %w", userID, err)
	}
	return nil
}

// ConfirmPassword сверяет пароль текущего пользователя перед чувствительным
// действием (смена почты, удаление аккаунта). Неверный — Invalid.
func (s *Service) ConfirmPassword(ctx context.Context, userID int64, password string) error {
	u, err := s.load(ctx, userID)
	if err != nil {
		return err
	}
	if !u.PasswordMatches(password) {
		return apperr.Invalid("пароль указан неверно")
	}
	return nil
}

// ChangeEmail записывает новую почту после подтверждения ссылкой из письма
// (internal/emailchange). Занятая почта — Conflict: между запросом и
// подтверждением её мог занять кто-то другой.
func (s *Service) ChangeEmail(ctx context.Context, userID int64, newEmail string) error {
	newEmail = strings.TrimSpace(newEmail)
	if newEmail == "" || !strings.Contains(newEmail, "@") {
		return apperr.Invalid("укажите корректный email")
	}
	if _, err := s.load(ctx, userID); err != nil {
		return err
	}
	err := s.tx.WithinTx(ctx, func(q db.Querier) error {
		return s.repo.SetEmail(ctx, q, userID, newEmail)
	})
	if errors.Is(err, usersport.ErrEmailExists) {
		return apperr.Conflict("эта почта уже занята другим аккаунтом")
	}
	if err != nil {
		return fmt.Errorf("смена почты пользователя %d: %w", userID, err)
	}
	return nil
}

// DeleteAccount удаляет аккаунт самого пользователя по паролю. Единственного
// администратора удалить нельзя (платформа осталась бы без админа), как и
// пользователя, у которого есть потоки: их сначала передают или удаляют.
// Событие UserDeleted уходит в outbox в той же транзакции — подписчики чистят
// проекции вне Postgres.
func (s *Service) DeleteAccount(ctx context.Context, userID int64, password string) error {
	u, err := s.load(ctx, userID)
	if err != nil {
		return err
	}
	if !u.PasswordMatches(password) {
		return apperr.Invalid("пароль указан неверно")
	}
	if u.Role() == usersdomain.RoleAdmin {
		n, err := s.repo.CountByRole(ctx, usersdomain.RoleAdmin)
		if err != nil {
			return err
		}
		if n <= 1 {
			return apperr.Conflict("вы единственный администратор — сначала назначьте другого")
		}
	}
	err = s.tx.WithinTx(ctx, func(q db.Querier) error {
		if err := s.repo.Delete(ctx, q, userID); err != nil {
			return err
		}
		return s.publisher.Publish(ctx, q, usersdomain.UserDeleted{UserID: userID})
	})
	if errors.Is(err, usersport.ErrHasDependents) {
		return apperr.Conflict("у вас есть потоки — передайте их другому владельцу или удалите, затем удалите аккаунт")
	}
	if err != nil {
		return fmt.Errorf("удаление аккаунта %d: %w", userID, err)
	}
	return nil
}
