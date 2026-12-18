package domain

import (
	"strings"
	"time"
	"unicode/utf8"

	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
)

// maxNoteLen — 200 символов, без вложений (см. CLAUDE.md, Волна 2, Блок 7).
const maxNoteLen = 200

// TeacherNote — короткая заметка преподавателя студенту, без ответа с его
// стороны (канал только для чтения, см. notifications). Не больше одной в
// день на пару (преподаватель, студент) — само правило проверяет
// application-слой (нужен поход в БД), здесь только форма самого текста.
type TeacherNote struct {
	id         int64
	teacherID  int64
	studentID  int64
	body       string
	occurredAt time.Time
}

func NewTeacherNote(teacherID, studentID int64, body string) (*TeacherNote, error) {
	body = strings.TrimSpace(body)
	if body == "" {
		return nil, apperr.Invalid("текст заметки обязателен")
	}
	if utf8.RuneCountInString(body) > maxNoteLen {
		return nil, apperr.Invalid("заметка не длиннее 200 символов")
	}
	return &TeacherNote{teacherID: teacherID, studentID: studentID, body: body}, nil
}

// MarkPersisted — заносит id/created_at, сгенерированные БД при INSERT.
func (n *TeacherNote) MarkPersisted(id int64, occurredAt time.Time) {
	n.id = id
	n.occurredAt = occurredAt
}

func (n *TeacherNote) ID() int64        { return n.id }
func (n *TeacherNote) TeacherID() int64 { return n.teacherID }
func (n *TeacherNote) StudentID() int64 { return n.studentID }
func (n *TeacherNote) Body() string     { return n.body }
