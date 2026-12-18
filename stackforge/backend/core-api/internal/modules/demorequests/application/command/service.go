// Package command — создание заявки (публичная форма) и смена её статуса.
package command

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	demorequestsport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/demorequests/application/port"
	demorequestsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/demorequests/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
)

type Service struct {
	repo      demorequestsport.Repository
	tx        db.Transactor
	publisher demorequestsport.EventPublisher
	// crm — nil, если CRM не настроена (CRM_URL/CRM_API_KEY пусты).
	crm     demorequestsport.CRMClient
	pageURL string
}

func NewService(repo demorequestsport.Repository, tx db.Transactor, publisher demorequestsport.EventPublisher, crm demorequestsport.CRMClient, pageURL string) *Service {
	return &Service{repo: repo, tx: tx, publisher: publisher, crm: crm, pageURL: pageURL}
}

// SendToCRM отправляет заявку в CRM ровно один раз: уже отправленную
// (есть ID сделки) пропускает — CRM на каждый вызов заводит новую сделку.
// Окончательный отказ CRM записывается в заявку и возвращается как
// ErrCRMRejected (подписчик его не повторяет); временная ошибка тоже
// записывается и возвращается как есть — её повторит брокер или админ.
func (s *Service) SendToCRM(ctx context.Context, id int64) (*demorequestsdomain.DemoRequest, error) {
	r, err := s.repo.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if r == nil {
		return nil, apperr.NotFound("заявка не найдена")
	}
	if r.InCRM() {
		return r, nil
	}
	if s.crm == nil {
		return r, demorequestsport.ErrCRMNotConfigured
	}
	// Проверка InCRM выше — только быстрый путь: консьюмер и кнопка админа
	// (или двойной клик) могут прочитать заявку одновременно. Отправляет
	// тот, кто взял аренду; остальные видят, что отправка уже идёт или
	// закончилась.
	claimed, err := s.repo.ClaimCRMSend(ctx, id, time.Now().Add(-crmSendLease))
	if err != nil {
		return nil, err
	}
	if !claimed {
		fresh, err := s.repo.FindByID(ctx, id)
		if err != nil {
			return nil, err
		}
		if fresh != nil && fresh.InCRM() {
			return fresh, nil
		}
		return fresh, demorequestsport.ErrCRMSendInProgress
	}
	message := "Заявка на демо StackForge."
	if c := strings.TrimSpace(r.Comment()); c != "" {
		message += "\n\n" + c
	}
	dealID, contactID, sendErr := s.crm.SubmitLead(ctx, demorequestsport.Lead{
		FullName: r.ContactName(), Phone: r.Phone(), Email: r.Email(),
		Company: r.Institution(), Message: message, PageURL: s.pageURL,
	})
	if sendErr != nil {
		r.MarkCRMFailed(sendErr.Error())
	} else {
		r.MarkSentToCRM(dealID, contactID, time.Now())
	}
	if err := s.repo.SaveCRM(ctx, r); err != nil {
		return nil, errors.Join(sendErr, err)
	}
	if sendErr != nil {
		return r, fmt.Errorf("отправка заявки %d в CRM: %w", id, sendErr)
	}
	return r, nil
}

// crmSendLease — сколько держится аренда отправки в CRM: заметно дольше
// таймаута HTTP-клиента CRM, чтобы живую отправку не перехватили, и
// достаточно коротко, чтобы упавшая не блокировала заявку надолго.
const crmSendLease = 2 * time.Minute

// duplicateWindow — в течение какого времени такая же заявка с той же
// почты считается повтором (двойной клик, повтор после обрыва сети), а не
// новой заявкой.
const duplicateWindow = 10 * time.Minute

// Create сохраняет заявку и в той же транзакции кладёт DemoRequested в
// outbox — отправка в CRM не может потерять заявку и не держит ответ форме.
// Повтор той же заявки в пределах duplicateWindow возвращает уже
// сохранённую — без второй строки и второго события (иначе вторая сделка
// в CRM).
func (s *Service) Create(ctx context.Context, institution, contactName, email, phone, comment string) (*demorequestsdomain.DemoRequest, error) {
	r, err := demorequestsdomain.NewDemoRequest(institution, contactName, email, phone, comment)
	if err != nil {
		return nil, err
	}
	var dup *demorequestsdomain.DemoRequest
	if err := s.tx.WithinTx(ctx, func(q db.Querier) error {
		var err error
		if dup, err = s.repo.FindDuplicate(ctx, q, r, time.Now().Add(-duplicateWindow)); err != nil || dup != nil {
			return err
		}
		if err := s.repo.Save(ctx, q, r); err != nil {
			return err
		}
		return s.publisher.Publish(ctx, q, demorequestsdomain.DemoRequested{
			RequestID: r.ID(), Institution: r.Institution(), ContactName: r.ContactName(),
			Email: r.Email(), Phone: r.Phone(), Comment: r.Comment(),
		})
	}); err != nil {
		return nil, err
	}
	if dup != nil {
		return dup, nil
	}
	return r, nil
}

func (s *Service) SetState(ctx context.Context, id int64, state string) (*demorequestsdomain.DemoRequest, error) {
	r, err := s.repo.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if r == nil {
		return nil, apperr.NotFound("заявка не найдена")
	}
	if err := r.SetState(state); err != nil {
		return nil, err
	}
	if err := s.tx.WithinTx(ctx, func(q db.Querier) error { return s.repo.Save(ctx, q, r) }); err != nil {
		return nil, err
	}
	return r, nil
}
