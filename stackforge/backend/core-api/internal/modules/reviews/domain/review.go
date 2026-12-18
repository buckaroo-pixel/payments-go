// Package domain — отзыв студента о платформенном курсе: оценка 1..5 и текст.
package domain

import (
	"strings"
	"time"
	"unicode/utf8"

	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
)

// MaxBody — длина текста отзыва.
const MaxBody = 2000

// Review — отзыв. Один на пару (курс, студент): повторная отправка правит его.
type Review struct {
	id        int64
	courseID  int64
	userID    int64
	rating    int
	body      string
	createdAt time.Time
	updatedAt time.Time
}

// NewReview проверяет оценку (1..5) и длину текста; текст обрезается по краям,
// пустой текст допустим (оценка без слов).
func NewReview(courseID, userID int64, rating int, body string) (*Review, error) {
	if rating < 1 || rating > 5 {
		return nil, apperr.Invalid("оценка должна быть от 1 до 5")
	}
	body = strings.TrimSpace(body)
	if utf8.RuneCountInString(body) > MaxBody {
		return nil, apperr.Invalid("отзыв длиннее 2000 символов")
	}
	return &Review{courseID: courseID, userID: userID, rating: rating, body: body}, nil
}

// Hydrate реконструирует отзыв из хранилища.
func Hydrate(id, courseID, userID int64, rating int, body string, createdAt, updatedAt time.Time) *Review {
	return &Review{id: id, courseID: courseID, userID: userID, rating: rating, body: body, createdAt: createdAt, updatedAt: updatedAt}
}

// MarkPersisted — вызывает адаптер хранения после записи.
func (r *Review) MarkPersisted(id int64, createdAt, updatedAt time.Time) {
	r.id, r.createdAt, r.updatedAt = id, createdAt, updatedAt
}

func (r *Review) ID() int64            { return r.id }
func (r *Review) CourseID() int64      { return r.courseID }
func (r *Review) UserID() int64        { return r.userID }
func (r *Review) Rating() int          { return r.rating }
func (r *Review) Body() string         { return r.body }
func (r *Review) CreatedAt() time.Time { return r.createdAt }
func (r *Review) UpdatedAt() time.Time { return r.updatedAt }

// Summary — сводка оценок курса: сколько отзывов и средняя (до десятых).
type Summary struct {
	Count   int
	Average float64
}
