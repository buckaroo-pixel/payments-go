// Package port — интерфейсы, которые нужны application-слою invites.
package port

import (
	"context"
	"errors"
	"time"

	invitesdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/invites/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
)

// ErrInviteRedeemed — попытка отозвать (удалить) уже погашенное
// приглашение: у него уже случился энролл, отзыв задним числом ничего не
// значит и не должен молча "получаться".
var ErrInviteRedeemed = errors.New("приглашение уже использовано")

// ErrInviteNotFound — отзыв приглашения, которого не существует.
var ErrInviteNotFound = errors.New("приглашение не найдено")

type Repository interface {
	// Save — без id вставляет приглашение, иначе гасит его — только если оно
	// ещё не погашено (ErrInviteRedeemed): одну ссылку одновременно не
	// погасят двое, и повтор не опубликует второй Redeemed.
	Save(ctx context.Context, q db.Querier, i *invitesdomain.Invite) error
	// FindReusableManual — в транзакции q берёт блокировку по (курс, email)
	// и ищет приглашение на этот email этого курса, которое повторный
	// запрос должен вернуть вместо создания нового: ещё живое непогашенное
	// или созданное после since (двойной клик для уже зарегистрированного —
	// оно погашено сразу). nil — нет, создавать новое.
	FindReusableManual(ctx context.Context, q db.Querier, courseID int64, email string, since time.Time) (*invitesdomain.Invite, error)
	FindByToken(ctx context.Context, token string) (*invitesdomain.Invite, error)
	// FindByID — приглашение по id; nil без ошибки, если его нет.
	FindByID(ctx context.Context, id int64) (*invitesdomain.Invite, error)
	FindPendingByEmail(ctx context.Context, email string) ([]*invitesdomain.Invite, error)
	// ListByCourse — страница приглашений курса, свежие сверху (id DESC,
	// курсор — id последнего на предыдущей странице), и их общее число.
	// pendingOnly — только ждущие: не погашены и не истекли.
	ListByCourse(ctx context.Context, courseID int64, pendingOnly bool, limit int, cursor int64) ([]*invitesdomain.Invite, int, error)
	Delete(ctx context.Context, id int64) error
	// RecordUse — в транзакции q записывает, что пользователь вошёл по
	// многоразовой ссылке, и увеличивает счётчик: added=false — этот
	// пользователь по ней уже записывался (повтор, не вторая запись);
	// ErrInviteExhausted — лимит исчерпан (запись откатывается).
	RecordUse(ctx context.Context, q db.Querier, inviteID, userID int64) (added bool, err error)
}

// ErrInviteExhausted — у многоразовой ссылки исчерпан лимит записей.
var ErrInviteExhausted = errors.New("лимит записей по ссылке исчерпан")

// Course — то, что invites знает о курсе: название. Собственный тип
// модуля, чужой доменный тип сюда не протекает (см. platform/composition/bridge).
type Course struct {
	Title string
}

// CourseReader, EnrollmentEnroller, UserReader — узкие порты: invites знает,
// что курс существует, создаёт энролл при погашении приглашения (пишущая
// операция — целится в enrollment/application/command) и ищет пользователя
// по email (чтобы погасить именное приглашение сразу, если он уже
// зарегистрирован), но не зависит от Service соседних модулей целиком.
type CourseReader interface {
	Get(ctx context.Context, id int64) (*Course, error)
}

type EnrollmentEnroller interface {
	Enroll(ctx context.Context, userID, courseID int64) error
}

// User — то, что invites знает о пользователе: идентификатор. Собственный тип
// модуля, чужой доменный тип сюда не протекает (см. platform/composition/bridge).
// Отсутствующий пользователь — nil без ошибки.
type User struct {
	ID int64
}

type UserReader interface {
	GetByEmail(ctx context.Context, email string) (*User, error)
}
