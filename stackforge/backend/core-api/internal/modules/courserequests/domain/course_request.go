// Package domain — заявка вуза на правку курса: преподаватель потока
// описывает, что нужно изменить в материалах, admin берёт её в работу и
// закрывает. Вложений нет — в MVP нет объектного хранилища, а
// имитировать загрузку файла нечем (см. CLAUDE.md, "Заглушек нет").
package domain

import (
	"strings"
	"time"
	"unicode/utf8"

	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
)

type State string

const (
	StateNew        State = "new"
	StateInProgress State = "in_progress"
	StateClosed     State = "closed"
)

func (s State) Valid() bool { return s == StateNew || s == StateInProgress || s == StateClosed }

const maxBodyLen = 2000

type CourseRequest struct {
	id        int64
	groupID   int64
	courseID  int64
	authorID  int64
	body      string
	state     State
	claimedBy *int64
	// persistedState — состояние в базе на момент чтения: Save переводит
	// заявку только из него — два админа не возьмут одну заявку оба, и
	// устаревшее "взять в работу" не откроет уже закрытую.
	persistedState State
	createdAt      time.Time
	updatedAt      time.Time
}

func NewCourseRequest(groupID, courseID, authorID int64, body string) (*CourseRequest, error) {
	body = strings.TrimSpace(body)
	if body == "" {
		return nil, apperr.Invalid("опишите, что нужно изменить в курсе")
	}
	if utf8.RuneCountInString(body) > maxBodyLen {
		return nil, apperr.Invalid("текст заявки не длиннее 2000 символов")
	}
	return &CourseRequest{groupID: groupID, courseID: courseID, authorID: authorID, body: body, state: StateNew}, nil
}

func Hydrate(id, groupID, courseID, authorID int64, body string, state State, claimedBy *int64, createdAt, updatedAt time.Time) *CourseRequest {
	return &CourseRequest{id: id, groupID: groupID, courseID: courseID, authorID: authorID, body: body, state: state, persistedState: state, claimedBy: claimedBy, createdAt: createdAt, updatedAt: updatedAt}
}

func (r *CourseRequest) MarkPersisted(id int64, createdAt, updatedAt time.Time) {
	r.id, r.createdAt, r.updatedAt = id, createdAt, updatedAt
	r.persistedState = r.state
}

// PersistedState — см. поле persistedState.
func (r *CourseRequest) PersistedState() State { return r.persistedState }

// Claim — взять новую заявку в работу; только new → in_progress.
func (r *CourseRequest) Claim(adminID int64) error {
	if r.state != StateNew {
		return apperr.Conflict("заявка уже взята в работу или закрыта")
	}
	r.state = StateInProgress
	r.claimedBy = &adminID
	return nil
}

// Close — закрыть заявку, которую уже взяли в работу.
func (r *CourseRequest) Close() error {
	if r.state != StateInProgress {
		return apperr.Conflict("закрыть можно только заявку в работе")
	}
	r.state = StateClosed
	return nil
}

func (r *CourseRequest) ID() int64            { return r.id }
func (r *CourseRequest) GroupID() int64       { return r.groupID }
func (r *CourseRequest) CourseID() int64      { return r.courseID }
func (r *CourseRequest) AuthorID() int64      { return r.authorID }
func (r *CourseRequest) Body() string         { return r.body }
func (r *CourseRequest) State() State         { return r.state }
func (r *CourseRequest) ClaimedBy() *int64    { return r.claimedBy }
func (r *CourseRequest) CreatedAt() time.Time { return r.createdAt }
