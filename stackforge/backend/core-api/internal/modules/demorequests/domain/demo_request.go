// Package domain — заявка вуза на демо с лендинга: кто просит (вуз,
// контактное лицо, почта/телефон) и статус обработки new → in_progress →
// closed, как у заявок на правку курса.
package domain

import (
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"

	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
)

const (
	StateNew        = "new"
	StateInProgress = "in_progress"
	StateClosed     = "closed"
)

type DemoRequest struct {
	id          int64
	institution string
	contactName string
	email       string
	phone       string
	comment     string
	state       string
	createdAt   time.Time
	updatedAt   time.Time

	// Отправка в CRM: ID сделки и контакта из ответа, время и последняя
	// ошибка. Есть ID сделки — заявка уже в CRM, повторно не шлём.
	crmDealID    string
	crmContactID string
	crmSyncedAt  *time.Time
	crmError     string
}

// NewDemoRequest проверяет поля формы: вуз и имя обязательны, почта —
// корректный адрес (по ней свяжутся), телефон и комментарий — по желанию.
func NewDemoRequest(institution, contactName, email, phone, comment string) (*DemoRequest, error) {
	institution = strings.TrimSpace(institution)
	contactName = strings.TrimSpace(contactName)
	email = strings.TrimSpace(email)
	phone = strings.TrimSpace(phone)
	comment = strings.TrimSpace(comment)

	switch {
	case runes(institution) < 2 || runes(institution) > 200:
		return nil, apperr.Invalid("укажите учебное заведение (до 200 символов)")
	case runes(contactName) < 2 || runes(contactName) > 120:
		return nil, apperr.Invalid("укажите, как к вам обращаться (до 120 символов)")
	case !validEmail(email):
		return nil, apperr.Invalid("укажите корректную почту — по ней мы свяжемся")
	case runes(phone) > 40:
		return nil, apperr.Invalid("телефон длиннее 40 символов")
	case runes(comment) > 2000:
		return nil, apperr.Invalid("комментарий длиннее 2000 символов")
	}
	return &DemoRequest{institution: institution, contactName: contactName, email: email, phone: phone, comment: comment, state: StateNew}, nil
}

func runes(s string) int { return utf8.RuneCountInString(s) }

func validEmail(s string) bool {
	if len(s) > 254 {
		return false
	}
	addr, err := mail.ParseAddress(s)
	return err == nil && addr.Address == s && strings.Contains(s, "@")
}

// Hydrate — реконструкция из БД, инварианты не перепроверяются.
func Hydrate(id int64, institution, contactName, email, phone, comment, state string, createdAt, updatedAt time.Time) *DemoRequest {
	return &DemoRequest{id: id, institution: institution, contactName: contactName, email: email, phone: phone, comment: comment, state: state, createdAt: createdAt, updatedAt: updatedAt}
}

// HydrateCRM — состояние отправки в CRM, отдельно от основных полей.
func (r *DemoRequest) HydrateCRM(dealID, contactID string, syncedAt *time.Time, crmError string) {
	r.crmDealID, r.crmContactID, r.crmSyncedAt, r.crmError = dealID, contactID, syncedAt, crmError
}

// InCRM — заявка уже создана в CRM.
func (r *DemoRequest) InCRM() bool { return r.crmDealID != "" }

// MarkSentToCRM — CRM приняла заявку; ошибка прошлых попыток стирается.
func (r *DemoRequest) MarkSentToCRM(dealID, contactID string, at time.Time) {
	r.crmDealID, r.crmContactID, r.crmSyncedAt, r.crmError = dealID, contactID, &at, ""
}

// MarkCRMFailed — последняя попытка не удалась; текст видит админ.
func (r *DemoRequest) MarkCRMFailed(msg string) { r.crmError = msg }

func (r *DemoRequest) CRMDealID() string       { return r.crmDealID }
func (r *DemoRequest) CRMContactID() string    { return r.crmContactID }
func (r *DemoRequest) CRMSyncedAt() *time.Time { return r.crmSyncedAt }
func (r *DemoRequest) CRMError() string        { return r.crmError }

func (r *DemoRequest) MarkPersisted(id int64, createdAt, updatedAt time.Time) {
	r.id, r.createdAt, r.updatedAt = id, createdAt, updatedAt
}

// SetState — только вперёд: new → in_progress → closed (закрыть можно и из new).
func (r *DemoRequest) SetState(state string) error {
	allowed := map[string][]string{
		StateNew:        {StateInProgress, StateClosed},
		StateInProgress: {StateClosed},
	}
	for _, s := range allowed[r.state] {
		if s == state {
			r.state = state
			return nil
		}
	}
	return apperr.Invalid("недопустимый переход статуса заявки: " + r.state + " → " + state)
}

func (r *DemoRequest) ID() int64            { return r.id }
func (r *DemoRequest) Institution() string  { return r.institution }
func (r *DemoRequest) ContactName() string  { return r.contactName }
func (r *DemoRequest) Email() string        { return r.email }
func (r *DemoRequest) Phone() string        { return r.phone }
func (r *DemoRequest) Comment() string      { return r.comment }
func (r *DemoRequest) State() string        { return r.state }
func (r *DemoRequest) CreatedAt() time.Time { return r.createdAt }
func (r *DemoRequest) UpdatedAt() time.Time { return r.updatedAt }

// DemoRequested — новая заявка; точка подключения отправки в CRM (подписчик
// в worker), полей ровно столько, сколько нужно карточке лида.
type DemoRequested struct {
	RequestID   int64  `json:"request_id"`
	Institution string `json:"institution"`
	ContactName string `json:"contact_name"`
	Email       string `json:"email"`
	Phone       string `json:"phone"`
	Comment     string `json:"comment"`
}

func (DemoRequested) Name() string { return "demorequests.DemoRequested" }
