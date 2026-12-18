package query

import (
	"context"
	"strings"

	usersport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/users/application/port"
	usersdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/users/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
)

// SearchLimit — сколько пользователей максимум отдаёт Search: это пикер
// (выпадающий список под полем), а не постраничный каталог.
const SearchLimit = 20

// Search — поиск пользователей по префиксу email или ника для админских
// пикеров (владелец потока, добавление студента). role — пусто (любая) или
// одна из ролей usersdomain; другое значение — ошибка валидации, а не
// тихо пустой ответ. Никогда не возвращает nil-срез.
func (s *Service) Search(ctx context.Context, q, role string) ([]*usersdomain.User, error) {
	switch role {
	case "", usersdomain.RoleStudent, usersdomain.RoleTeacher, usersdomain.RoleAdmin:
	default:
		return nil, apperr.Invalid("неизвестная роль: " + role)
	}
	list, err := s.repo.Search(ctx, strings.TrimSpace(q), role, SearchLimit)
	if err != nil {
		return nil, err
	}
	if list == nil {
		list = []*usersdomain.User{}
	}
	return list, nil
}

// SearchStudents — пикер «добавить студента в поток» для преподавателя:
// только студенты и только по нику. Email в ответ не уходит (см. HTTP-адаптер).
func (s *Service) SearchStudents(ctx context.Context, q string) ([]*usersdomain.User, error) {
	list, err := s.repo.SearchByNickname(ctx, strings.TrimSpace(q), usersdomain.RoleStudent, SearchLimit)
	if err != nil {
		return nil, err
	}
	if list == nil {
		list = []*usersdomain.User{}
	}
	return list, nil
}

// SearchPublic — безопасный поиск соперника для пользовательских экранов:
// все роли, только по публичному нику. Email репозиторий читает как часть
// агрегата, но HTTP-адаптер его наружу не сериализует.
func (s *Service) SearchPublic(ctx context.Context, q string) ([]*usersdomain.User, error) {
	list, err := s.repo.SearchByNickname(ctx, strings.TrimSpace(q), "", SearchLimit)
	if err != nil {
		return nil, err
	}
	if list == nil {
		list = []*usersdomain.User{}
	}
	return list, nil
}

// AdminPageLimit — потолок страницы списка пользователей админа.
const AdminPageLimit = 100

// ListAdmin — страница пользователей для админа: поиск, фильтры роли и
// статуса, порядок и смещение. Неизвестное значение фильтра — ошибка
// валидации, а не тихо пустой список.
func (s *Service) ListAdmin(ctx context.Context, f usersport.AdminFilter) ([]usersdomain.AdminItem, int, error) {
	switch f.Role {
	case "", usersdomain.RoleStudent, usersdomain.RoleTeacher, usersdomain.RoleAdmin:
	default:
		return nil, 0, apperr.Invalid("неизвестная роль: " + f.Role)
	}
	switch f.Status {
	case "", usersport.StatusBlocked, usersport.StatusUnverified, usersport.StatusInactive:
	default:
		return nil, 0, apperr.Invalid("неизвестный статус: " + f.Status)
	}
	switch f.Sort {
	case "", usersport.SortCreated, usersport.SortNickname, usersport.SortLastSeen:
	default:
		return nil, 0, apperr.Invalid("неизвестный порядок: " + f.Sort)
	}
	if f.Limit <= 0 || f.Limit > AdminPageLimit {
		f.Limit = AdminPageLimit
	}
	return s.repo.ListAdmin(ctx, f)
}
