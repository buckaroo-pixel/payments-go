package command

import (
	"context"
	"errors"
	"testing"
	"time"

	usersport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/users/application/port"
	usersdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/users/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/event"
)

// accountRepo — хранилище в памяти по id: то, что сохранено, то и читается.
type accountRepo struct {
	usersport.Repository
	users  map[int64]*usersdomain.User
	hashes map[int64]string
	saves  int
}

func (r *accountRepo) FindByID(_ context.Context, id int64) (*usersdomain.User, error) {
	return r.users[id], nil
}

func (r *accountRepo) Save(_ context.Context, _ db.Querier, u *usersdomain.User) error {
	r.saves++
	r.users[u.ID()] = u
	return nil
}

// SetRole/MarkEmailVerified — узкие записи, как в Postgres-адаптере: меняют
// только своё поле уже сохранённого пользователя.
func (r *accountRepo) SetRole(_ context.Context, _ db.Querier, id int64, role string) error {
	r.saves++
	u := r.users[id]
	r.users[id] = usersdomain.Hydrate(u.ID(), u.Email(), u.PasswordHash(), u.EmailVerified(), role, u.Nickname(), u.FirstName(), u.LastName(), u.Bio(), u.CreatedAt(), u.UpdatedAt())
	return nil
}

func (r *accountRepo) MarkEmailVerified(_ context.Context, _ db.Querier, id int64) error {
	r.saves++
	u := r.users[id]
	r.users[id] = usersdomain.Hydrate(u.ID(), u.Email(), u.PasswordHash(), true, u.Role(), u.Nickname(), u.FirstName(), u.LastName(), u.Bio(), u.CreatedAt(), u.UpdatedAt())
	return nil
}

func (r *accountRepo) SetPasswordHash(_ context.Context, id int64, hash string) error {
	r.hashes[id] = hash
	return nil
}

func newAccountRepo(t *testing.T) *accountRepo {
	t.Helper()
	hash, err := usersdomain.HashPassword("old-password")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	return &accountRepo{
		users: map[int64]*usersdomain.User{
			1: usersdomain.Hydrate(1, "admin@x.test", hash, true, usersdomain.RoleAdmin, "admin", "", "", "", now, now),
			2: usersdomain.Hydrate(2, "st@x.test", hash, false, usersdomain.RoleStudent, "st", "", "", "", now, now),
		},
		hashes: map[int64]string{},
	}
}

func kind(err error) apperr.Kind {
	var ae *apperr.Error
	if errors.As(err, &ae) {
		return ae.Kind
	}
	return -1
}

func TestChangeRoleCommand(t *testing.T) {
	repo := newAccountRepo(t)
	s := NewService(repo, fakeTx{}, fakePublisher{})
	ctx := context.Background()

	u, err := s.ChangeRole(ctx, 1, 2, usersdomain.RoleTeacher)
	if err != nil || u.Role() != usersdomain.RoleTeacher || repo.users[2].Role() != usersdomain.RoleTeacher {
		t.Fatalf("student → teacher: err=%v", err)
	}
	if _, err := s.ChangeRole(ctx, 1, 1, usersdomain.RoleStudent); kind(err) != apperr.KindForbidden {
		t.Fatalf("самопонижение: ожидали Forbidden, err=%v", err)
	}
	if _, err := s.ChangeRole(ctx, 1, 99, usersdomain.RoleTeacher); kind(err) != apperr.KindNotFound {
		t.Fatalf("несуществующий пользователь: ожидали NotFound, err=%v", err)
	}
}

func TestChangePasswordCommand(t *testing.T) {
	repo := newAccountRepo(t)
	s := NewService(repo, fakeTx{}, fakePublisher{})
	ctx := context.Background()

	if err := s.ChangePassword(ctx, 2, "wrong-password", "new-password"); kind(err) != apperr.KindInvalid {
		t.Fatalf("неверный текущий: ожидали Invalid, err=%v", err)
	}
	if _, ok := repo.hashes[2]; ok {
		t.Fatal("при неверном текущем пароле хеш не должен записываться")
	}
	if err := s.ChangePassword(ctx, 2, "old-password", "new-password"); err != nil {
		t.Fatalf("смена пароля: %v", err)
	}
	stored := usersdomain.Hydrate(2, "", repo.hashes[2], false, "", "", "", "", "", time.Now(), time.Now())
	if !stored.PasswordMatches("new-password") {
		t.Fatal("записан хеш не нового пароля")
	}
}

func TestVerifyEmailIdempotent(t *testing.T) {
	repo := newAccountRepo(t)
	s := NewService(repo, fakeTx{}, fakePublisher{})
	ctx := context.Background()

	if err := s.VerifyEmail(ctx, 2); err != nil {
		t.Fatal(err)
	}
	if !repo.users[2].EmailVerified() || repo.saves != 1 {
		t.Fatalf("ожидали одно сохранение с email_verified=true, saves=%d", repo.saves)
	}
	if err := s.VerifyEmail(ctx, 2); err != nil || repo.saves != 1 {
		t.Fatalf("повторное подтверждение не должно пересохранять: err=%v saves=%d", err, repo.saves)
	}
}

// acctRepo — репозиторий для сценариев смены почты и удаления аккаунта.
type acctRepo struct {
	usersport.Repository
	user      *usersdomain.User
	admins    int
	deleted   bool
	deleteErr error
	emailErr  error
	newEmail  string
}

func (r *acctRepo) FindByID(context.Context, int64) (*usersdomain.User, error) { return r.user, nil }
func (r *acctRepo) CountByRole(context.Context, string) (int, error)           { return r.admins, nil }
func (r *acctRepo) Delete(context.Context, db.Querier, int64) error {
	if r.deleteErr != nil {
		return r.deleteErr
	}
	r.deleted = true
	return nil
}
func (r *acctRepo) SetEmail(_ context.Context, _ db.Querier, _ int64, email string) error {
	if r.emailErr != nil {
		return r.emailErr
	}
	r.newEmail = email
	return nil
}

type recordingPublisher struct{ events []event.Event }

func (p *recordingPublisher) Publish(_ context.Context, _ db.Querier, e event.Event) error {
	p.events = append(p.events, e)
	return nil
}

func userWithPassword(t *testing.T, role string) *usersdomain.User {
	t.Helper()
	hash, err := usersdomain.HashPassword("password1")
	if err != nil {
		t.Fatal(err)
	}
	return usersdomain.Hydrate(7, "me@x.test", hash, true, role, "me", "Имя", "Фамилия", "", time.Now(), time.Now())
}

func TestDeleteAccount(t *testing.T) {
	ctx := context.Background()

	t.Run("неверный пароль — не удаляет", func(t *testing.T) {
		repo := &acctRepo{user: userWithPassword(t, usersdomain.RoleStudent)}
		s := NewService(repo, fakeTx{}, &recordingPublisher{})
		if err := s.DeleteAccount(ctx, 7, "wrong"); err == nil || repo.deleted {
			t.Fatalf("err=%v deleted=%v", err, repo.deleted)
		}
	})

	t.Run("удаляет и публикует UserDeleted", func(t *testing.T) {
		repo := &acctRepo{user: userWithPassword(t, usersdomain.RoleStudent)}
		pub := &recordingPublisher{}
		s := NewService(repo, fakeTx{}, pub)
		if err := s.DeleteAccount(ctx, 7, "password1"); err != nil || !repo.deleted {
			t.Fatalf("err=%v deleted=%v", err, repo.deleted)
		}
		if len(pub.events) != 1 || pub.events[0].Name() != "users.UserDeleted" {
			t.Fatalf("события: %v", pub.events)
		}
	})

	t.Run("единственного администратора удалить нельзя", func(t *testing.T) {
		repo := &acctRepo{user: userWithPassword(t, usersdomain.RoleAdmin), admins: 1}
		s := NewService(repo, fakeTx{}, &recordingPublisher{})
		var ae *apperr.Error
		if err := s.DeleteAccount(ctx, 7, "password1"); !errors.As(err, &ae) || ae.Kind != apperr.KindConflict || repo.deleted {
			t.Fatalf("err=%v deleted=%v", err, repo.deleted)
		}
	})

	t.Run("при другом админе можно", func(t *testing.T) {
		repo := &acctRepo{user: userWithPassword(t, usersdomain.RoleAdmin), admins: 2}
		s := NewService(repo, fakeTx{}, &recordingPublisher{})
		if err := s.DeleteAccount(ctx, 7, "password1"); err != nil || !repo.deleted {
			t.Fatalf("err=%v deleted=%v", err, repo.deleted)
		}
	})

	t.Run("есть потоки — понятный конфликт", func(t *testing.T) {
		repo := &acctRepo{user: userWithPassword(t, usersdomain.RoleTeacher), deleteErr: usersport.ErrHasDependents}
		s := NewService(repo, fakeTx{}, &recordingPublisher{})
		var ae *apperr.Error
		if err := s.DeleteAccount(ctx, 7, "password1"); !errors.As(err, &ae) || ae.Kind != apperr.KindConflict {
			t.Fatalf("err=%v", err)
		}
	})
}

func TestChangeEmail(t *testing.T) {
	ctx := context.Background()
	repo := &acctRepo{user: userWithPassword(t, usersdomain.RoleStudent)}
	s := NewService(repo, fakeTx{}, &recordingPublisher{})

	if err := s.ChangeEmail(ctx, 7, "  new@x.test "); err != nil || repo.newEmail != "new@x.test" {
		t.Fatalf("err=%v email=%q", err, repo.newEmail)
	}
	if err := s.ChangeEmail(ctx, 7, "not-an-email"); err == nil {
		t.Fatal("некорректная почта должна отклоняться")
	}

	repo.emailErr = usersport.ErrEmailExists
	var ae *apperr.Error
	if err := s.ChangeEmail(ctx, 7, "taken@x.test"); !errors.As(err, &ae) || ae.Kind != apperr.KindConflict {
		t.Fatalf("занятая почта: err=%v", err)
	}
}

func TestConfirmPassword(t *testing.T) {
	repo := &acctRepo{user: userWithPassword(t, usersdomain.RoleStudent)}
	s := NewService(repo, fakeTx{}, &recordingPublisher{})
	if err := s.ConfirmPassword(context.Background(), 7, "password1"); err != nil {
		t.Fatal(err)
	}
	if err := s.ConfirmPassword(context.Background(), 7, "nope"); err == nil {
		t.Fatal("неверный пароль должен отклоняться")
	}
}
