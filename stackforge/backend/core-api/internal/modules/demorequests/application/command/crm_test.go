package command

import (
	"context"
	"errors"
	"testing"
	"time"

	demorequestsport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/demorequests/application/port"
	demorequestsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/demorequests/domain"
)

type memRepo struct {
	demorequestsport.Repository
	r    *demorequestsdomain.DemoRequest
	busy bool
}

func (m *memRepo) FindByID(context.Context, int64) (*demorequestsdomain.DemoRequest, error) {
	return m.r, nil
}
func (m *memRepo) SaveCRM(context.Context, *demorequestsdomain.DemoRequest) error { return nil }

// ClaimCRMSend — аренду даёт, пока её никто не держит (busy имитирует
// параллельного отправителя).
func (m *memRepo) ClaimCRMSend(context.Context, int64, time.Time) (bool, error) {
	return !m.busy, nil
}

type fakeCRM struct {
	calls int
	err   error
}

func (f *fakeCRM) SubmitLead(context.Context, demorequestsport.Lead) (string, string, error) {
	f.calls++
	if f.err != nil {
		return "", "", f.err
	}
	return "d_1", "c_1", nil
}

func newRequest() *demorequestsdomain.DemoRequest {
	return demorequestsdomain.Hydrate(7, "МГТУ", "Анна", "a@b.ru", "", "", demorequestsdomain.StateNew, time.Now(), time.Now())
}

// CRM на каждый вызов создаёт новую сделку — отправленная заявка второй раз не уходит.
func TestSendToCRMOnce(t *testing.T) {
	repo := &memRepo{r: newRequest()}
	crm := &fakeCRM{}
	s := NewService(repo, nil, nil, crm, "https://x/")
	for i := 0; i < 2; i++ {
		r, err := s.SendToCRM(context.Background(), 7)
		if err != nil || !r.InCRM() || r.CRMDealID() != "d_1" {
			t.Fatalf("попытка %d: %v %+v", i, err, r)
		}
	}
	if crm.calls != 1 {
		t.Errorf("вызовов CRM = %d, ожидали 1", crm.calls)
	}
}

// Отказ CRM записывается в заявку, повторная отправка после исправления проходит.
func TestSendToCRMFailureRecorded(t *testing.T) {
	repo := &memRepo{r: newRequest()}
	crm := &fakeCRM{err: errors.Join(demorequestsport.ErrCRMRejected, errors.New("400 crm_invalid_input"))}
	s := NewService(repo, nil, nil, crm, "")
	r, err := s.SendToCRM(context.Background(), 7)
	if !errors.Is(err, demorequestsport.ErrCRMRejected) || r.CRMError() == "" || r.InCRM() {
		t.Fatalf("отказ: err=%v ошибка=%q", err, r.CRMError())
	}
	crm.err = nil
	r, err = s.SendToCRM(context.Background(), 7)
	if err != nil || !r.InCRM() || r.CRMError() != "" {
		t.Fatalf("повтор: err=%v %+v", err, r)
	}
}

func TestSendToCRMNotConfigured(t *testing.T) {
	s := NewService(&memRepo{r: newRequest()}, nil, nil, nil, "")
	if _, err := s.SendToCRM(context.Background(), 7); !errors.Is(err, demorequestsport.ErrCRMNotConfigured) {
		t.Fatalf("без CRM: %v", err)
	}
}

// Заявку прямо сейчас отправляет другой запрос (консьюмер или админ) —
// второй в CRM не ходит: CRM завела бы вторую сделку.
func TestSendToCRMSkipsWhileAnotherSends(t *testing.T) {
	repo := &memRepo{r: newRequest(), busy: true}
	crm := &fakeCRM{}
	s := NewService(repo, nil, nil, crm, "https://x/")
	if _, err := s.SendToCRM(context.Background(), 7); !errors.Is(err, demorequestsport.ErrCRMSendInProgress) {
		t.Fatalf("SendToCRM() = %v, ожидали ErrCRMSendInProgress", err)
	}
	if crm.calls != 0 {
		t.Fatalf("вызовов CRM %d, ожидали 0", crm.calls)
	}
}
