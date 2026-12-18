package command

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	usersport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/users/application/port"
	usersdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/users/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/event"
)

// fakeRepo — занятые ники без учёта регистра, как индекс в БД.
type fakeRepo struct {
	usersport.Repository
	taken map[string]bool
	saved *usersdomain.User
}

func (f *fakeRepo) Save(_ context.Context, _ db.Querier, u *usersdomain.User) error {
	key := strings.ToLower(u.Nickname())
	if f.taken[key] {
		return usersport.ErrNicknameExists
	}
	f.taken[key] = true
	u.MarkPersisted(1, time.Now(), time.Now())
	f.saved = u
	return nil
}

func (f *fakeRepo) FindByID(context.Context, int64) (*usersdomain.User, error) {
	return usersdomain.Hydrate(1, "me@x.test", "x", true, usersdomain.RoleStudent, "me", "", "", "", time.Now(), time.Now()), nil
}

type fakeTx struct{}

func (fakeTx) WithinTx(ctx context.Context, fn func(q db.Querier) error) error { return fn(nil) }

type fakePublisher struct{}

func (fakePublisher) Publish(context.Context, db.Querier, event.Event) error { return nil }

// Ник из email занят — подбирается свободный с суффиксом.
func TestCreateGeneratedNicknameTakenGetsSuffix(t *testing.T) {
	repo := &fakeRepo{taken: map[string]bool{"student": true}}
	s := NewService(repo, fakeTx{}, fakePublisher{})
	u, err := s.Create(context.Background(), "student@x.test", "x", usersdomain.RoleStudent, "", "Имя", "Фамилия")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if !strings.HasPrefix(u.Nickname(), "student_") || usersdomain.ValidateNickname(u.Nickname()) != nil {
		t.Fatalf("ник = %q, ожидали student_<число>", u.Nickname())
	}
}

// Свой занятый ник — ошибка, а не молчаливая подмена.
func TestCreateChosenNicknameTaken(t *testing.T) {
	repo := &fakeRepo{taken: map[string]bool{"neo": true}}
	s := NewService(repo, fakeTx{}, fakePublisher{})
	if _, err := s.Create(context.Background(), "a@x.test", "x", usersdomain.RoleStudent, "Neo", "Имя", "Фамилия"); !errors.Is(err, usersport.ErrNicknameExists) {
		t.Fatalf("ошибка = %v, ожидали ErrNicknameExists", err)
	}
}

// Смена ника на занятый — 409 с понятным текстом.
func TestUpdateProfileNicknameTaken(t *testing.T) {
	repo := &fakeRepo{taken: map[string]bool{"neo": true}}
	s := NewService(repo, fakeTx{}, fakePublisher{})
	_, err := s.UpdateProfile(context.Background(), 1, "NEO", "Имя", "Фамилия", nil)
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Kind != apperr.KindConflict {
		t.Fatalf("ошибка = %v, ожидали Conflict", err)
	}
}

// Регистрация без имени или фамилии отклоняется до записи в БД.
func TestCreateRequiresName(t *testing.T) {
	s := NewService(&fakeRepo{}, fakeTx{}, fakePublisher{})
	if _, err := s.Create(context.Background(), "a@x.test", "x", usersdomain.RoleStudent, "", "", "Фамилия"); err == nil {
		t.Fatal("регистрация без имени должна отклоняться")
	}
	if _, err := s.Create(context.Background(), "a@x.test", "x", usersdomain.RoleStudent, "", "Имя", ""); err == nil {
		t.Fatal("регистрация без фамилии должна отклоняться")
	}
}
