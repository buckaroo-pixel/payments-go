package postgres

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	usersport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/users/application/port"
	usersdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/users/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db/dbtest"
)

// Роль и подтверждение почты пишутся узкими записями, а Save их не трогает:
// правка профиля, загруженного до смены роли админом, не вернёт старую роль.
func TestRoleAndEmailVerifiedNarrowWrites(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	r := NewRepository(pool)
	email := fmt.Sprintf("role_%d@role.test", time.Now().UnixNano())
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM core.users WHERE email = $1`, email) })

	u, err := usersdomain.NewUser(email, "x", usersdomain.RoleStudent, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Save(ctx, pool, u); err != nil {
		t.Fatal(err)
	}
	stale, err := r.FindByID(ctx, u.ID())
	if err != nil || stale == nil {
		t.Fatalf("FindByID: %v", err)
	}

	if err := r.SetRole(ctx, pool, u.ID(), usersdomain.RoleTeacher); err != nil {
		t.Fatal(err)
	}
	if err := r.MarkEmailVerified(ctx, pool, u.ID()); err != nil {
		t.Fatal(err)
	}
	// Профиль, загруженный до смены роли, сохраняется поверх.
	if err := stale.UpdateProfile(time.Now(), stale.Nickname(), "Имя", "Фамилия"); err != nil {
		t.Fatal(err)
	}
	if err := r.Save(ctx, pool, stale); err != nil {
		t.Fatalf("сохранение профиля: %v", err)
	}

	got, err := r.FindByID(ctx, u.ID())
	if err != nil || got == nil {
		t.Fatalf("FindByID: %v", err)
	}
	if got.Role() != usersdomain.RoleTeacher || !got.EmailVerified() || got.FirstName() != "Имя" {
		t.Fatalf("роль=%s email_verified=%v имя=%q, ожидали teacher/true/Имя", got.Role(), got.EmailVerified(), got.FirstName())
	}
}

// Удаление пользователя каскадно убирает его данные и отпускает оценки,
// выставленные им (graded_by → NULL, миграция 60); поток во владении держит
// удаление (ErrHasDependents); смена почты уважает уникальность.
func TestDeleteAndSetEmail(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	r := NewRepository(pool)

	mk := func(prefix string) *usersdomain.User {
		u, err := usersdomain.NewUser(fmt.Sprintf("%s_%d@del.test", prefix, time.Now().UnixNano()), "x", usersdomain.RoleStudent, "")
		if err != nil {
			t.Fatal(err)
		}
		if err := r.Save(ctx, pool, u); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			_, _ = pool.Exec(ctx, `DELETE FROM core.groups WHERE owner_id = $1`, u.ID())
			_, _ = pool.Exec(ctx, `DELETE FROM core.users WHERE id = $1`, u.ID())
		})
		return u
	}

	owner := mk("owner")
	plain := mk("plain")
	other := mk("other")

	// SetEmail: свободный адрес принимается и считается подтверждённым, занятый — ErrEmailExists.
	fresh := fmt.Sprintf("fresh_%d@del.test", time.Now().UnixNano())
	if err := r.SetEmail(ctx, pool, plain.ID(), fresh); err != nil {
		t.Fatal(err)
	}
	got, _ := r.FindByID(ctx, plain.ID())
	if got.Email() != fresh || !got.EmailVerified() {
		t.Fatalf("после SetEmail: %q verified=%v", got.Email(), got.EmailVerified())
	}
	if err := r.SetEmail(ctx, pool, plain.ID(), other.Email()); !errors.Is(err, usersport.ErrEmailExists) {
		t.Fatalf("занятый адрес: err=%v", err)
	}

	// Обычное удаление проходит.
	if err := r.Delete(ctx, pool, plain.ID()); err != nil {
		t.Fatal(err)
	}
	if u, _ := r.FindByID(ctx, plain.ID()); u != nil {
		t.Fatal("пользователь не удалён")
	}

	// Владелец потока удалить себя не может.
	courseID := dbtest.Course(t, pool)
	if _, err := pool.Exec(ctx, `INSERT INTO core.groups (name, institution, term, course_id, owner_id) VALUES ('g', 'v', 't', $1, $2)`, courseID, owner.ID()); err != nil {
		t.Fatal(err)
	}
	if err := r.Delete(ctx, pool, owner.ID()); !errors.Is(err, usersport.ErrHasDependents) {
		t.Fatalf("владелец потока: err=%v, ожидали ErrHasDependents", err)
	}
	if n, err := r.CountByRole(ctx, usersdomain.RoleStudent); err != nil || n < 1 {
		t.Fatalf("CountByRole: n=%d err=%v", n, err)
	}
}
