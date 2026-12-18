package domain

import (
	"errors"
	"testing"
	"time"

	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
)

func kindOf(t *testing.T, err error) apperr.Kind {
	t.Helper()
	var ae *apperr.Error
	if !errors.As(err, &ae) {
		t.Fatalf("ошибка %v не apperr", err)
	}
	return ae.Kind
}

func TestChangeRole(t *testing.T) {
	u := Hydrate(5, "u@x.test", "", false, RoleStudent, "u", "", "", "", time.Now(), time.Now())
	if err := u.ChangeRole(RoleTeacher, 1); err != nil || u.Role() != RoleTeacher {
		t.Fatalf("student → teacher: err=%v role=%s", err, u.Role())
	}
	if err := u.ChangeRole("superuser", 1); err == nil || kindOf(t, err) != apperr.KindInvalid {
		t.Fatalf("неизвестная роль должна отклоняться как Invalid, err=%v", err)
	}
	if u.Role() != RoleTeacher {
		t.Fatalf("после отказа роль изменилась: %s", u.Role())
	}
}

// Админ не может понизить себя, но может понизить другого админа и
// «переназначить» себе ту же роль.
func TestChangeRoleSelfDemotion(t *testing.T) {
	admin := Hydrate(1, "a@x.test", "", true, RoleAdmin, "a", "", "", "", time.Now(), time.Now())
	if err := admin.ChangeRole(RoleStudent, 1); err == nil || kindOf(t, err) != apperr.KindForbidden {
		t.Fatalf("самопонижение должно быть Forbidden, err=%v", err)
	}
	if admin.Role() != RoleAdmin {
		t.Fatalf("роль изменилась: %s", admin.Role())
	}
	if err := admin.ChangeRole(RoleAdmin, 1); err != nil {
		t.Fatalf("admin → admin для себя: %v", err)
	}
	other := Hydrate(2, "b@x.test", "", true, RoleAdmin, "b", "", "", "", time.Now(), time.Now())
	if err := other.ChangeRole(RoleTeacher, 1); err != nil || other.Role() != RoleTeacher {
		t.Fatalf("понижение другого админа: err=%v role=%s", err, other.Role())
	}
}

func TestChangePassword(t *testing.T) {
	hash, err := HashPassword("old-password")
	if err != nil {
		t.Fatal(err)
	}
	u := &User{passwordHash: hash}

	if _, err := u.ChangePassword("wrong", "new-password"); err == nil || kindOf(t, err) != apperr.KindInvalid {
		t.Fatalf("неверный текущий пароль должен отклоняться, err=%v", err)
	}
	if _, err := u.ChangePassword("old-password", "short"); err == nil {
		t.Fatal("короткий новый пароль должен отклоняться")
	}
	if _, err := u.ChangePassword("old-password", "old-password"); err == nil {
		t.Fatal("новый пароль, равный текущему, должен отклоняться")
	}
	if !u.PasswordMatches("old-password") {
		t.Fatal("после отказов пароль не должен меняться")
	}

	newHash, err := u.ChangePassword("old-password", "new-password")
	if err != nil {
		t.Fatalf("смена пароля: %v", err)
	}
	if newHash == "" || newHash == "new-password" || newHash != u.PasswordHash() {
		t.Fatalf("ожидали bcrypt-хеш нового пароля в агрегате, получили %q", newHash)
	}
	if !u.PasswordMatches("new-password") || u.PasswordMatches("old-password") {
		t.Fatal("после смены должен подходить только новый пароль")
	}
}

func TestValidateNewPasswordCountsRunes(t *testing.T) {
	if err := ValidateNewPassword("пароль12"); err != nil {
		t.Fatalf("8 символов кириллицей должны проходить: %v", err)
	}
	if err := ValidateNewPassword("пароль1"); err == nil {
		t.Fatal("7 символов не должны проходить, даже если байтов больше 8")
	}
}

func TestMarkEmailVerified(t *testing.T) {
	u := &User{}
	u.MarkEmailVerified()
	u.MarkEmailVerified()
	if !u.EmailVerified() {
		t.Fatal("ожидали email_verified=true")
	}
}
