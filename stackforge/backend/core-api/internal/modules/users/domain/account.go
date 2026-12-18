package domain

import (
	"unicode/utf8"

	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
)

// MinPasswordLength — общая нижняя граница длины пароля: регистрация, сброс
// по ссылке и смена из профиля проверяют одно и то же правило.
const MinPasswordLength = 8

// ValidateNewPassword — правило для любого нового пароля. Считаются символы,
// а не байты: кириллический пароль из 8 букв не должен считаться «длиннее».
func ValidateNewPassword(plain string) error {
	if utf8.RuneCountInString(plain) < MinPasswordLength {
		return apperr.Invalid("пароль должен быть не короче 8 символов")
	}
	return nil
}

// IsValidRole — три роли платформы, те же, что и в CHECK-constraint
// core.users.role.
func IsValidRole(role string) bool {
	switch role {
	case RoleStudent, RoleTeacher, RoleAdmin:
		return true
	}
	return false
}

// ChangeRole меняет роль пользователя по решению администратора actorID.
// Админ не может понизить сам себя: так на платформе всегда остаётся хотя
// бы тот админ, который делает изменение, — «последнего админа» не
// потерять. Понизить другого админа можно.
func (u *User) ChangeRole(newRole string, actorID int64) error {
	if !IsValidRole(newRole) {
		return apperr.Invalid("роль должна быть одной из: student, teacher, admin")
	}
	if actorID == u.id && u.role == RoleAdmin && newRole != RoleAdmin {
		return apperr.Forbidden("нельзя снять роль администратора с самого себя")
	}
	u.role = newRole
	return nil
}

// ChangePassword — смена пароля самим пользователем: текущий пароль обязан
// совпасть, новый — пройти ValidateNewPassword и отличаться от текущего.
// Возвращает bcrypt-хеш нового пароля; записывает его command.Service через
// узкий путь Repository.SetPasswordHash (как и сброс по ссылке).
func (u *User) ChangePassword(current, next string) (string, error) {
	if !u.PasswordMatches(current) {
		return "", apperr.Invalid("текущий пароль указан неверно")
	}
	if err := ValidateNewPassword(next); err != nil {
		return "", err
	}
	if current == next {
		return "", apperr.Invalid("новый пароль совпадает с текущим")
	}
	hash, err := HashPassword(next)
	if err != nil {
		return "", err
	}
	u.passwordHash = hash
	return hash, nil
}

// MarkEmailVerified — почта подтверждена переходом по ссылке из письма.
// Повторный вызов ничего не меняет. Флаг ни на что не влияет как гейт (SMTP
// может быть не настроен — блокировать нельзя), см. CLAUDE.md, «Авторизация».
func (u *User) MarkEmailVerified() {
	u.emailVerified = true
}
