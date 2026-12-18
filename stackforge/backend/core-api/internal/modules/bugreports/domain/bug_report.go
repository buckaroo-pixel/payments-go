// Package domain — баг-репорт пользователя: текст, страница и браузер, с
// которых он отправлен, и статус обработки new → closed.
package domain

import (
	"strings"
	"time"
	"unicode/utf8"

	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
)

const (
	StateNew    = "new"
	StateClosed = "closed"

	maxBody      = 4000
	minBody      = 10
	maxPagePath  = 300
	maxUserAgent = 300
)

type BugReport struct {
	id        int64
	userID    int64
	body      string
	pagePath  string
	userAgent string
	state     string
	createdAt time.Time
	updatedAt time.Time
}

// NewBugReport проверяет репорт: описание обязательно (от 10 до 4000
// символов), страница и браузер — служебные, длинное обрезается, а не
// отвергается (репорт важнее аккуратности служебного поля).
func NewBugReport(userID int64, body, pagePath, userAgent string) (*BugReport, error) {
	body = strings.TrimSpace(body)
	switch n := utf8.RuneCountInString(body); {
	case n < minBody:
		return nil, apperr.Invalid("опишите проблему подробнее — хотя бы пару слов")
	case n > maxBody:
		return nil, apperr.Invalid("описание длиннее 4000 символов")
	}
	return &BugReport{
		userID: userID, body: body, state: StateNew,
		pagePath:  truncate(strings.TrimSpace(pagePath), maxPagePath),
		userAgent: truncate(strings.TrimSpace(userAgent), maxUserAgent),
	}, nil
}

func truncate(s string, max int) string {
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	return string([]rune(s)[:max])
}

// Hydrate — реконструкция из БД, инварианты не перепроверяются.
func Hydrate(id, userID int64, body, pagePath, userAgent, state string, createdAt, updatedAt time.Time) *BugReport {
	return &BugReport{id: id, userID: userID, body: body, pagePath: pagePath, userAgent: userAgent, state: state, createdAt: createdAt, updatedAt: updatedAt}
}

func (r *BugReport) MarkPersisted(id int64, createdAt, updatedAt time.Time) {
	r.id, r.createdAt, r.updatedAt = id, createdAt, updatedAt
}

// SetState — new ↔ closed; повтор того же состояния не ошибка.
func (r *BugReport) SetState(state string) error {
	if state != StateNew && state != StateClosed {
		return apperr.Invalid("неизвестный статус баг-репорта: " + state)
	}
	r.state = state
	return nil
}

func (r *BugReport) ID() int64            { return r.id }
func (r *BugReport) UserID() int64        { return r.userID }
func (r *BugReport) Body() string         { return r.body }
func (r *BugReport) PagePath() string     { return r.pagePath }
func (r *BugReport) UserAgent() string    { return r.userAgent }
func (r *BugReport) State() string        { return r.state }
func (r *BugReport) CreatedAt() time.Time { return r.createdAt }
func (r *BugReport) UpdatedAt() time.Time { return r.updatedAt }

// Item — репорт для списка админа вместе с подписью автора (чтение).
type Item struct {
	Report   *BugReport
	Nickname string
	Email    string
}
