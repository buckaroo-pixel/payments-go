package postgres_test

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	demorequestspostgres "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/demorequests/adapters/out/postgres"
	demorequestscommand "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/demorequests/application/command"
	demorequestsport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/demorequests/application/port"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db/dbtest"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/event"
)

type countingPublisher struct{ n atomic.Int32 }

func (p *countingPublisher) Publish(context.Context, db.Querier, event.Event) error {
	p.n.Add(1)
	return nil
}

// slowCRM — держит вызов, чтобы параллельные отправки точно пересеклись.
type slowCRM struct{ calls atomic.Int32 }

func (c *slowCRM) SubmitLead(context.Context, demorequestsport.Lead) (string, string, error) {
	c.calls.Add(1)
	time.Sleep(150 * time.Millisecond)
	return "deal-1", "contact-1", nil
}

// Двойная отправка формы (в том числе одновременная) — одна заявка и одно
// событие DemoRequested, то есть одна сделка в CRM; другая почта или
// другой текст — уже другая заявка.
func TestCreateDeduplicatesRepeatedForm(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	pub := &countingPublisher{}
	s := demorequestscommand.NewService(demorequestspostgres.NewRepository(pool), db.NewTransactor(pool), pub, nil, "https://x/")
	email := dbtest.Unique("demo") + "@repo.test"
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM core.demo_requests WHERE lower(email) = lower($1)`, email) })

	var wg sync.WaitGroup
	ids := make([]int64, 3)
	for i := range ids {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r, err := s.Create(ctx, "Тестовый вуз", "Анна", email, "", "хотим демо")
			if err != nil {
				t.Errorf("Create: %v", err)
				return
			}
			ids[i] = r.ID()
		}()
	}
	wg.Wait()
	if ids[0] == 0 || ids[1] != ids[0] || ids[2] != ids[0] {
		t.Fatalf("заявки %v — ожидали одну и ту же", ids)
	}
	if pub.n.Load() != 1 {
		t.Fatalf("DemoRequested опубликован %d раз, ожидали 1", pub.n.Load())
	}
	other, err := s.Create(ctx, "Тестовый вуз", "Анна", email, "", "и ещё вопрос")
	if err != nil || other.ID() == ids[0] {
		t.Fatalf("другой комментарий — новая заявка: id=%d err=%v", other.ID(), err)
	}
}

// Консьюмер и кнопка админа (или двойной клик) отправляют одну заявку
// одновременно — CRM вызывается ровно один раз.
func TestSendToCRMConcurrentCallsCRMOnce(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	repo := demorequestspostgres.NewRepository(pool)
	crm := &slowCRM{}
	s := demorequestscommand.NewService(repo, db.NewTransactor(pool), &countingPublisher{}, crm, "https://x/")
	email := dbtest.Unique("crm") + "@repo.test"
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM core.demo_requests WHERE lower(email) = lower($1)`, email) })
	r, err := s.Create(ctx, "Тестовый вуз", "Анна", email, "", "")
	if err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	var inProgress atomic.Int32
	for range 3 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := s.SendToCRM(ctx, r.ID())
			switch {
			case err == nil:
			case errors.Is(err, demorequestsport.ErrCRMSendInProgress):
				inProgress.Add(1)
			default:
				t.Errorf("SendToCRM: %v", err)
			}
		}()
	}
	wg.Wait()
	if crm.calls.Load() != 1 {
		t.Fatalf("вызовов CRM %d, ожидали 1", crm.calls.Load())
	}
	got, err := repo.FindByID(ctx, r.ID())
	if err != nil || !got.InCRM() {
		t.Fatalf("заявка не отмечена отправленной: %+v err=%v", got, err)
	}
	// После отправки — повтор просто отдаёт заявку, без вызова CRM.
	if _, err := s.SendToCRM(ctx, r.ID()); err != nil || crm.calls.Load() != 1 {
		t.Fatalf("повтор после отправки: err=%v вызовов=%d", err, crm.calls.Load())
	}
}
