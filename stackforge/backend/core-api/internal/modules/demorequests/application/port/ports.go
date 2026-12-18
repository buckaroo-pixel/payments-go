// Package port — интерфейсы application-слоя demorequests.
package port

import (
	"context"
	"errors"
	"time"

	demorequestsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/demorequests/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/event"
)

type Repository interface {
	Save(ctx context.Context, q db.Querier, r *demorequestsdomain.DemoRequest) error
	FindByID(ctx context.Context, id int64) (*demorequestsdomain.DemoRequest, error)
	// List — страница заявок, свежие сверху (id DESC, курсор — id последней
	// на предыдущей странице, 0 — с начала), и их общее число по фильтру;
	// state пустой — все.
	List(ctx context.Context, state string, limit int, cursor int64) ([]*demorequestsdomain.DemoRequest, int, error)
	// SaveCRM — узкая запись состояния отправки в CRM (не трогает статус);
	// заодно снимает аренду отправки (см. ClaimCRMSend).
	SaveCRM(ctx context.Context, r *demorequestsdomain.DemoRequest) error
	// ClaimCRMSend — атомарно берёт аренду отправки заявки в CRM: только
	// если сделки ещё нет и никто не отправляет прямо сейчас (или его аренда
	// старше staleBefore — отправитель упал). false — отправлять нельзя.
	// CRM заводит новую сделку на каждый вызов, поэтому консьюмер и кнопка
	// админа (или двойной клик) не должны отправить одну заявку дважды.
	ClaimCRMSend(ctx context.Context, id int64, staleBefore time.Time) (bool, error)
	// FindDuplicate — в транзакции q берёт блокировку по email заявки и
	// ищет такую же заявку (те же вуз, контакт, почта, телефон, комментарий),
	// поданную после since. nil — дубля нет. Двойная отправка формы (или
	// повтор после обрыва сети) не должна плодить вторую заявку и вторую
	// сделку в CRM.
	FindDuplicate(ctx context.Context, q db.Querier, r *demorequestsdomain.DemoRequest, since time.Time) (*demorequestsdomain.DemoRequest, error)
}

// ErrCRMSendInProgress — эту заявку прямо сейчас отправляет другой запрос
// (консьюмер или админ); результат запишет он.
var ErrCRMSendInProgress = apperr.Conflict("заявка уже отправляется в CRM — обновите страницу через минуту")

// Lead — заявка в том виде, в каком её принимает CRM.
type Lead struct {
	FullName string
	Phone    string
	Email    string
	Company  string
	Message  string
	PageURL  string
}

// CRMClient — отправка лида в CRM. Ошибку, которую повтор не исправит
// (CRM отвергла данные или ключ), адаптер оборачивает в ErrCRMRejected.
type CRMClient interface {
	SubmitLead(ctx context.Context, lead Lead) (dealID, contactID string, err error)
}

// ErrCRMRejected — CRM отказала окончательно (4xx, кроме 429): повторять
// бессмысленно, ошибка записывается в заявку.
var ErrCRMRejected = errors.New("CRM отклонила заявку")

// ErrCRMNotConfigured — CRM_URL/CRM_API_KEY не заданы: отправка выключена.
var ErrCRMNotConfigured = errors.New("отправка в CRM не настроена")

type EventPublisher interface {
	Publish(ctx context.Context, q db.Querier, e event.Event) error
}
