package postgres_test

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	invitespostgres "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/invites/adapters/out/postgres"
	invitescommand "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/invites/application/command"
	invitesport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/invites/application/port"
	invitesdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/invites/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db/dbtest"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/event"
)

type eventCounter struct {
	mu     sync.Mutex
	byName map[string]int
}

func (p *eventCounter) Publish(_ context.Context, _ db.Querier, e event.Event) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.byName == nil {
		p.byName = map[string]int{}
	}
	p.byName[e.Name()]++
	return nil
}

func (p *eventCounter) count(name string) int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.byName[name]
}

type anyCourse struct{}

func (anyCourse) Get(context.Context, int64) (*invitesport.Course, error) {
	return &invitesport.Course{Title: "курс"}, nil
}

type enrollCounter struct{ n atomic.Int32 }

func (e *enrollCounter) Enroll(context.Context, int64, int64) error {
	e.n.Add(1)
	return nil
}

type usersByEmail map[string]int64

func (u usersByEmail) GetByEmail(_ context.Context, email string) (*invitesport.User, error) {
	if id, ok := u[email]; ok {
		return &invitesport.User{ID: id}, nil
	}
	return nil, nil
}

func newService(t *testing.T, users usersByEmail) (*invitescommand.Service, *eventCounter, *enrollCounter) {
	pool := dbtest.Pool(t)
	pub, enr := &eventCounter{}, &enrollCounter{}
	return invitescommand.NewService(invitespostgres.NewRepository(pool), db.NewTransactor(pool), pub, anyCourse{}, enr, users), pub, enr
}

// Ссылку-приглашение одновременно гасят двое: проходит один, второй
// получает отказ, Redeemed опубликован один раз. Повтор победителя
// (двойной клик, «назад») — успех без второго события.
func TestRedeemLinkConcurrentAndRepeat(t *testing.T) {
	s, pub, enr := newService(t, usersByEmail{})
	pool := dbtest.Pool(t)
	ctx := context.Background()
	courseID := dbtest.Course(t, pool)
	teacher, a, b := dbtest.User(t, pool), dbtest.User(t, pool), dbtest.User(t, pool)

	inv, err := s.CreateLink(ctx, courseID, teacher, 0)
	if err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	var ok, conflict atomic.Int32
	winner := atomic.Int64{}
	for _, user := range []int64{a, b} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := s.Redeem(ctx, inv.Token(), user)
			if err == nil {
				ok.Add(1)
				winner.Store(user)
				return
			}
			if e, isApp := apperr.As(err); isApp && e.Kind == apperr.KindConflict {
				conflict.Add(1)
				return
			}
			t.Errorf("Redeem: %v", err)
		}()
	}
	wg.Wait()
	if ok.Load() != 1 || conflict.Load() != 1 {
		t.Fatalf("успехов %d, отказов %d — ожидали 1 и 1", ok.Load(), conflict.Load())
	}
	if _, err := s.Redeem(ctx, inv.Token(), winner.Load()); err != nil {
		t.Fatalf("повтор погасившего: %v, ожидали успех", err)
	}
	if n := pub.count(invitesdomain.Redeemed{}.Name()); n != 1 {
		t.Fatalf("Redeemed опубликован %d раз, ожидали 1", n)
	}
	if enr.n.Load() != 2 {
		t.Fatalf("энроллов %d, ожидали 2 (первое погашение и идемпотентный повтор)", enr.n.Load())
	}
}

// Двойная отправка именного приглашения — одно приглашение и одно письмо
// (Created), и для ещё не зарегистрированного, и для уже
// зарегистрированного email.
func TestCreateManualRepeatReturnsSameInvite(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	courseID := dbtest.Course(t, pool)
	teacher, registered := dbtest.User(t, pool), dbtest.User(t, pool)
	newEmail := dbtest.Unique("invite") + "@example.com"
	regEmail := dbtest.Unique("invite-reg") + "@example.com"
	s, pub, _ := newService(t, usersByEmail{regEmail: registered})

	for _, email := range []string{newEmail, regEmail} {
		var wg sync.WaitGroup
		ids := make([]int64, 3)
		for i := range ids {
			wg.Add(1)
			go func() {
				defer wg.Done()
				inv, err := s.CreateManual(ctx, courseID, teacher, email, 24*time.Hour)
				if err != nil {
					t.Errorf("CreateManual(%s): %v", email, err)
					return
				}
				ids[i] = inv.ID()
			}()
		}
		wg.Wait()
		if ids[0] == 0 || ids[1] != ids[0] || ids[2] != ids[0] {
			t.Fatalf("%s: приглашения %v — ожидали одно", email, ids)
		}
	}
	if n := pub.count(invitesdomain.Created{}.Name()); n != 2 {
		t.Fatalf("Created опубликован %d раз, ожидали 2 (по одному на email)", n)
	}
	if n := pub.count(invitesdomain.Redeemed{}.Name()); n != 1 {
		t.Fatalf("Redeemed опубликован %d раз, ожидали 1 (зарегистрированный email)", n)
	}
}

// Многоразовая ссылка с лимитом 2: записываются двое разных, третий получает
// отказ, повтор уже записавшегося — успех без второго события; Redeemed — по
// одному на человека.
func TestRedeemReusableLinkLimitAndRepeat(t *testing.T) {
	s, pub, enr := newService(t, usersByEmail{})
	pool := dbtest.Pool(t)
	ctx := context.Background()
	courseID := dbtest.Course(t, pool)
	teacher, a, b, c := dbtest.User(t, pool), dbtest.User(t, pool), dbtest.User(t, pool), dbtest.User(t, pool)

	two := 2
	inv, err := s.CreateReusableLink(ctx, courseID, teacher, 0, &two)
	if err != nil {
		t.Fatal(err)
	}
	for _, u := range []int64{a, b, a} {
		if _, err := s.Redeem(ctx, inv.Token(), u); err != nil {
			t.Fatalf("вход пользователя %d: %v", u, err)
		}
	}
	if _, err := s.Redeem(ctx, inv.Token(), c); err == nil {
		t.Fatal("третий вход при лимите 2 должен быть отвергнут")
	}
	if got := pub.count("invites.Redeemed"); got != 2 {
		t.Errorf("Redeemed: %d, ожидали 2", got)
	}
	if got := enr.n.Load(); got != 3 {
		t.Errorf("Enroll вызван %d раз, ожидали 3 (2 записи + идемпотентный повтор)", got)
	}
}
