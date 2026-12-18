// Package query — операции users, которые только читают (GetByID/GetByEmail).
package query

import (
	"context"
	"strings"
	"time"

	usersport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/users/application/port"
	usersdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/users/domain"
)

type Service struct {
	repo usersport.Repository
}

func NewService(repo usersport.Repository) *Service {
	return &Service{repo: repo}
}

func (s *Service) GetByID(ctx context.Context, id int64) (*usersdomain.User, error) {
	return s.repo.FindByID(ctx, id)
}

// GetMany — батч вместо N вызовов GetByID (ники сразу всей страницы
// лидерборда), см. package doc в adapters/out/postgres.
func (s *Service) GetMany(ctx context.Context, ids []int64) ([]*usersdomain.User, error) {
	return s.repo.FindByIDs(ctx, ids)
}

// GetByLogin — вход по email или нику: '@' в нике запрещён
// (usersdomain.ValidateNickname), поэтому логин с '@' — всегда email.
func (s *Service) GetByLogin(ctx context.Context, login string) (*usersdomain.User, error) {
	if strings.Contains(login, "@") {
		return s.repo.FindByEmail(ctx, login)
	}
	return s.repo.FindByNickname(ctx, login)
}

// GetByNickname — только по нику (без учёта регистра), в отличие от
// GetByLogin: адрес публичного профиля не должен находить человека по почте.
func (s *Service) GetByNickname(ctx context.Context, nickname string) (*usersdomain.User, error) {
	if strings.Contains(nickname, "@") {
		return nil, nil
	}
	return s.repo.FindByNickname(ctx, nickname)
}

// GetByEmail — нужен и логину (проверка пароля), и invites, чтобы понять,
// зарегистрирован ли уже приглашаемый пользователь.
func (s *Service) GetByEmail(ctx context.Context, email string) (*usersdomain.User, error) {
	return s.repo.FindByEmail(ctx, email)
}

// LastSeenAt — момент последнего логина/рефреша; nil, если пользователь
// никогда не логинился после накатки колонки (см. миграцию). Единственный
// потребитель — колонка "внимание" в ростере группы.
func (s *Service) LastSeenAt(ctx context.Context, userID int64) (*time.Time, error) {
	return s.repo.FindLastSeenAt(ctx, userID)
}

// LastSeenAtBatch — LastSeenAt для набора пользователей одним запросом
// (сводка потоков в обзоре мастерской); кто ни разу не заходил, в карте
// отсутствует.
func (s *Service) LastSeenAtBatch(ctx context.Context, userIDs []int64) (map[int64]time.Time, error) {
	return s.repo.FindLastSeenAtBatch(ctx, userIDs)
}

// Avatar — сохранённый код аватара ("" — не выбирал, рисуется аватар по
// умолчанию); found=false — пользователя нет.
func (s *Service) Avatar(ctx context.Context, userID int64) (string, bool, error) {
	return s.repo.FindAvatar(ctx, userID)
}
