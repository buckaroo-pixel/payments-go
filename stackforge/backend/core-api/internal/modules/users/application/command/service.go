// Package command — операции users, которые мутируют состояние
// (Create/SetPassword/UpdateProfile).
package command

import (
	"context"
	"errors"
	"math/rand/v2"
	"strings"
	"time"

	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/avatar"
	usersport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/users/application/port"
	usersdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/users/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
)

type Service struct {
	repo      usersport.Repository
	tx        db.Transactor
	publisher usersport.EventPublisher
}

func NewService(repo usersport.Repository, tx db.Transactor, publisher usersport.EventPublisher) *Service {
	return &Service{repo: repo, tx: tx, publisher: publisher}
}

// Create заводит нового пользователя (см. internal/authhttp/http.go) —
// пользователь появляется ровно один раз, в момент регистрации, поэтому
// UserRegistered публикуется прямо отсюда, без отдельной эвристики
// "первый ли это вход".
//
// nickname пустой — ник берётся из email, и если он занят, подбирается
// свободный с числовым суффиксом (попытка — отдельная транзакция: после
// нарушения уникальности транзакция Postgres уже прервана). Свой ник,
// если занят, — ошибка ErrNicknameExists: человек выбрал его сам.
func (s *Service) Create(ctx context.Context, email, passwordHash, role, nickname, firstName, lastName string) (*usersdomain.User, error) {
	generated := strings.TrimSpace(nickname) == ""
	base := usersdomain.DefaultNickname(email)
	for attempt := 0; ; attempt++ {
		candidate := nickname
		if generated && attempt > 0 {
			candidate = usersdomain.NicknameWithSuffix(base, 1000+rand.IntN(9000))
		}
		u, err := usersdomain.NewUser(email, passwordHash, role, candidate)
		if err != nil {
			return nil, err
		}
		if err := u.SetName(firstName, lastName); err != nil {
			return nil, err
		}
		err = s.tx.WithinTx(ctx, func(q db.Querier) error {
			if err := s.repo.Save(ctx, q, u); err != nil {
				return err
			}
			return s.publisher.Publish(ctx, q, usersdomain.UserRegistered{UserID: u.ID(), Email: u.Email()})
		})
		if generated && errors.Is(err, usersport.ErrNicknameExists) && attempt < maxNicknameAttempts {
			continue
		}
		if err != nil {
			return nil, err
		}
		return u, nil
	}
}

// maxNicknameAttempts — сколько раз подбирать свободный ник с суффиксом,
// прежде чем сдаться (9000 вариантов на базу — с запасом).
const maxNicknameAttempts = 5

// SetPassword — узкий путь для восстановления пароля (internal/authhttp):
// не грузит и не пересохраняет весь агрегат, только хеш пароля.
func (s *Service) SetPassword(ctx context.Context, userID int64, newPasswordHash string) error {
	return s.repo.SetPasswordHash(ctx, userID, newPasswordHash)
}

// Touch отмечает момент последнего логина/рефреша (internal/authhttp) —
// единственный потребитель last_seen_at — колонка "внимание" в ростере
// группы ("не заходил N дней"). Троттлинг (не чаще раза в 10 минут) — в
// самом запросе репозитория (условный UPDATE), не здесь: не грузим и не
// пересохраняем агрегат ради одного технического поля.
func (s *Service) Touch(ctx context.Context, userID int64) error {
	return s.repo.Touch(ctx, userID)
}

// SetAvatar — пользователь сохраняет свой аватар из конструктора. Выбор
// проверяется по каталогу (все варианты есть, пара фон/шлем не запрещена);
// PUT итогового состояния — повтор ничего не меняет.
func (s *Service) SetAvatar(ctx context.Context, userID int64, choice avatar.Choice) error {
	if err := avatar.Kabuto().Validate(choice); err != nil {
		return err
	}
	return s.repo.SetAvatar(ctx, userID, choice.Code())
}

// UpdateProfile — самообслуживание: пользователь правит свой ник/имя/
// фамилию и «о себе» (bio == nil — не трогать: старые клиенты поле не
// шлют). Не годится для чужого профиля — вызывающая сторона (http.go)
// сама берёт userID из текущей сессии, id со стороны не принимается.
func (s *Service) UpdateProfile(ctx context.Context, userID int64, nickname, firstName, lastName string, bio *string) (*usersdomain.User, error) {
	u, err := s.repo.FindByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if u == nil {
		return nil, apperr.NotFound("пользователь не найден")
	}
	if err := u.UpdateProfile(time.Now(), nickname, firstName, lastName); err != nil {
		return nil, err
	}
	if bio != nil {
		if err := u.SetBio(*bio); err != nil {
			return nil, err
		}
	}
	if err := s.tx.WithinTx(ctx, func(q db.Querier) error {
		return s.repo.Save(ctx, q, u)
	}); err != nil {
		if errors.Is(err, usersport.ErrNicknameExists) {
			return nil, apperr.Conflict("этот никнейм уже занят")
		}
		return nil, err
	}
	return u, nil
}

// SuggestNickname — свободный случайный ник для кнопки «Придумать» в профиле.
// Занятость проверяется без учёта регистра; подряд занятые варианты (маловероятно)
// — ошибка Conflict, пользователь нажмёт ещё раз.
func (s *Service) SuggestNickname(ctx context.Context) (string, error) {
	for range maxNicknameAttempts {
		candidate := usersdomain.RandomNickname(rand.IntN)
		u, err := s.repo.FindByNickname(ctx, candidate)
		if err != nil {
			return "", err
		}
		if u == nil {
			return candidate, nil
		}
	}
	return "", apperr.Conflict("не удалось подобрать свободный никнейм, попробуйте ещё раз")
}
