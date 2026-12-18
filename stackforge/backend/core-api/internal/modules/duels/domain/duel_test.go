package domain

import (
	"testing"
	"time"

	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
)

const (
	challenger int64 = 1
	opponent   int64 = 2
	stranger   int64 = 3
)

func newTestDuel(t *testing.T) *Duel {
	t.Helper()
	d, err := NewDuel(100, challenger, opponent, ModeFriendly)
	if err != nil {
		t.Fatalf("NewDuel() вернул ошибку: %v", err)
	}
	return d
}

func TestModeValid(t *testing.T) {
	cases := map[Mode]bool{ModeFriendly: true, ModeRanked: true, Mode("casual"): false, Mode(""): false}
	for mode, want := range cases {
		if got := mode.Valid(); got != want {
			t.Errorf("Mode(%q).Valid() = %v, ожидали %v", mode, got, want)
		}
	}
}

func TestNewDuelRejectsSelfChallenge(t *testing.T) {
	if _, err := NewDuel(100, challenger, challenger, ModeFriendly); err == nil {
		t.Error("нельзя вызвать на дуэль самого себя")
	}
}

func TestNewDuelRejectsInvalidMode(t *testing.T) {
	if _, err := NewDuel(100, challenger, opponent, Mode("casual")); err == nil {
		t.Error("невалидный mode должен быть отклонён")
	}
}

func TestNewDuelStartsPending(t *testing.T) {
	d := newTestDuel(t)
	if d.Status() != StatusPending {
		t.Errorf("Status() = %v, ожидали pending сразу после создания", d.Status())
	}
}

func TestAcceptOnlyByOpponent(t *testing.T) {
	d := newTestDuel(t)
	if err := d.Accept(stranger); err == nil {
		t.Error("принять вызов должен только приглашённый")
	}
	if err := d.Accept(challenger); err == nil {
		t.Error("вызвавший не может сам принять свой вызов")
	}
	if d.Status() != StatusPending {
		t.Error("неудачный Accept не должен менять статус")
	}

	before := time.Now()
	if err := d.Accept(opponent); err != nil {
		t.Fatalf("Accept() вернул ошибку: %v", err)
	}
	if d.Status() != StatusActive {
		t.Errorf("Status() = %v, ожидали active после Accept", d.Status())
	}
	if d.StartedAt() == nil {
		t.Error("StartedAt() должен быть заполнен после Accept")
	} else if d.StartedAt().Before(before.Add(StartDelay-time.Second)) || d.StartedAt().After(before.Add(StartDelay+time.Second)) {
		t.Errorf("StartedAt() = %v, ожидался общий старт примерно через %v", d.StartedAt(), StartDelay)
	}
}

func TestAcceptRejectsAlreadyAnswered(t *testing.T) {
	d := newTestDuel(t)
	if err := d.Accept(opponent); err != nil {
		t.Fatalf("Accept() вернул ошибку: %v", err)
	}
	if err := d.Accept(opponent); err == nil {
		t.Error("повторный Accept уже активной дуэли должен быть отклонён")
	}
}

func TestDeclineOnlyByOpponent(t *testing.T) {
	d := newTestDuel(t)
	if err := d.Decline(challenger); err == nil {
		t.Error("отклонить вызов должен только приглашённый")
	}
	if err := d.Decline(opponent); err != nil {
		t.Fatalf("Decline() вернул ошибку: %v", err)
	}
	if d.Status() != StatusDeclined {
		t.Errorf("Status() = %v, ожидали declined", d.Status())
	}
}

func TestCancelOnlyByChallenger(t *testing.T) {
	d := newTestDuel(t)
	if err := d.Cancel(opponent); err == nil {
		t.Error("отменить вызов должен только вызвавший")
	}
	if err := d.Cancel(challenger); err != nil {
		t.Fatalf("Cancel() вернул ошибку: %v", err)
	}
	if d.Status() != StatusCancelled {
		t.Errorf("Status() = %v, ожидали cancelled", d.Status())
	}
}

func TestCancelAndDeclineRejectAlreadyAnsweredDuel(t *testing.T) {
	d := newTestDuel(t)
	if err := d.Decline(opponent); err != nil {
		t.Fatalf("Decline() вернул ошибку: %v", err)
	}
	if err := d.Cancel(challenger); err == nil {
		t.Error("нельзя отменить уже отклонённый вызов")
	}
}

func TestWinRequiresActiveDuel(t *testing.T) {
	d := newTestDuel(t)
	if err := d.Win(challenger); err == nil {
		t.Error("Win на ещё не принятой (pending) дуэли должен быть отклонён")
	}
}

func TestWinRequiresParticipant(t *testing.T) {
	d := newTestDuel(t)
	if err := d.Accept(opponent); err != nil {
		t.Fatalf("Accept() вернул ошибку: %v", err)
	}
	if err := d.Win(stranger); err == nil {
		t.Error("победителем не может быть тот, кто не участвует в дуэли")
	}
}

func TestWinHappyPath(t *testing.T) {
	d := newTestDuel(t)
	if err := d.Accept(opponent); err != nil {
		t.Fatalf("Accept() вернул ошибку: %v", err)
	}
	if err := d.Win(opponent); err != nil {
		t.Fatalf("Win() вернул ошибку: %v", err)
	}
	if d.Status() != StatusFinished {
		t.Errorf("Status() = %v, ожидали finished", d.Status())
	}
	if d.WinnerID() == nil || *d.WinnerID() != opponent {
		t.Errorf("WinnerID() = %v, ожидали %d", d.WinnerID(), opponent)
	}
	if d.FinishedAt() == nil {
		t.Error("FinishedAt() должен быть заполнен после Win")
	}
}

func TestWinRejectsAlreadyFinishedDuel(t *testing.T) {
	d := newTestDuel(t)
	if err := d.Accept(opponent); err != nil {
		t.Fatalf("Accept() вернул ошибку: %v", err)
	}
	if err := d.Win(opponent); err != nil {
		t.Fatalf("Win() вернул ошибку: %v", err)
	}
	if err := d.Win(challenger); err == nil {
		t.Error("Win на уже завершённой дуэли должен быть отклонён")
	}
}

func TestExpirePendingInviteAfterTimeout(t *testing.T) {
	d := &Duel{status: StatusPending, createdAt: time.Now().Add(-11 * time.Minute)}
	if !d.Expire(time.Now()) {
		t.Error("Expire() должен вернуть true для просроченного pending-приглашения (>10 минут)")
	}
	if d.status != StatusExpired {
		t.Errorf("status = %v, ожидали expired", d.status)
	}
}

func TestExpirePendingInviteNotYetTimedOut(t *testing.T) {
	d := &Duel{status: StatusPending, createdAt: time.Now().Add(-5 * time.Minute)}
	if d.Expire(time.Now()) {
		t.Error("Expire() не должен трогать приглашение младше 10 минут")
	}
	if d.status != StatusPending {
		t.Errorf("status = %v, ожидали остаться pending", d.status)
	}
}

// Expire больше не трогает активную гонку — с Волны 2 (Блок 1) её
// разрешение (победитель по счёту тестов, рейтинг) идёт через
// PastRaceDeadline/ResolveExpiry в application/query, не через голую
// перестановку статуса.
func TestExpireDoesNotTouchActiveRace(t *testing.T) {
	startedAt := time.Now().Add(-31 * time.Minute)
	d := &Duel{status: StatusActive, createdAt: time.Now().Add(-40 * time.Minute), startedAt: &startedAt}
	if d.Expire(time.Now()) {
		t.Error("Expire() не должен трогать активную гонку")
	}
	if d.status != StatusActive {
		t.Errorf("status = %v, ожидали active", d.status)
	}
}

func TestPastRaceDeadlineAfterTimeout(t *testing.T) {
	startedAt := time.Now().Add(-31 * time.Minute)
	d := &Duel{status: StatusActive, startedAt: &startedAt}
	if !d.PastRaceDeadline(time.Now()) {
		t.Error("PastRaceDeadline() должен вернуть true для гонки старше 30 минут")
	}
}

func TestPastRaceDeadlineBeforeTimeout(t *testing.T) {
	startedAt := time.Now().Add(-5 * time.Minute)
	d := &Duel{status: StatusActive, startedAt: &startedAt}
	if d.PastRaceDeadline(time.Now()) {
		t.Error("PastRaceDeadline() не должен сработать раньше 30 минут")
	}
}

func TestPastRaceDeadlineIgnoresNonActiveStatus(t *testing.T) {
	startedAt := time.Now().Add(-time.Hour)
	d := &Duel{status: StatusFinished, startedAt: &startedAt}
	if d.PastRaceDeadline(time.Now()) {
		t.Error("PastRaceDeadline() должен смотреть только на активные дуэли")
	}
}

func TestResolveExpiryWithWinner(t *testing.T) {
	startedAt := time.Now().Add(-31 * time.Minute)
	d := &Duel{id: 1, challengerID: 1, opponentID: 2, status: StatusActive, startedAt: &startedAt}
	winnerID := int64(1)
	if !d.ResolveExpiry(time.Now(), &winnerID) {
		t.Fatal("ResolveExpiry() должен вернуть true для просроченной гонки")
	}
	if d.status != StatusExpired {
		t.Errorf("status = %v, ожидали expired", d.status)
	}
	if d.winnerID == nil || *d.winnerID != winnerID {
		t.Errorf("winnerID = %v, ожидали %d", d.winnerID, winnerID)
	}
	if d.finishedAt == nil {
		t.Error("finishedAt должен быть проставлен")
	}
}

func TestResolveExpiryDraw(t *testing.T) {
	startedAt := time.Now().Add(-31 * time.Minute)
	d := &Duel{id: 1, challengerID: 1, opponentID: 2, status: StatusActive, startedAt: &startedAt}
	if !d.ResolveExpiry(time.Now(), nil) {
		t.Fatal("ResolveExpiry() должен вернуть true для просроченной гонки")
	}
	if d.status != StatusExpired {
		t.Errorf("status = %v, ожидали expired", d.status)
	}
	if d.winnerID != nil {
		t.Errorf("winnerID = %v, ожидали nil (ничья)", d.winnerID)
	}
}

func TestResolveExpiryFalseBeforeDeadline(t *testing.T) {
	startedAt := time.Now().Add(-5 * time.Minute)
	d := &Duel{id: 1, challengerID: 1, opponentID: 2, status: StatusActive, startedAt: &startedAt}
	if d.ResolveExpiry(time.Now(), nil) {
		t.Error("ResolveExpiry() не должен сработать раньше дедлайна")
	}
	if d.status != StatusActive {
		t.Error("status не должен измениться раньше дедлайна")
	}
}

func TestConcedeSetsOtherParticipantAsWinner(t *testing.T) {
	d := &Duel{id: 1, challengerID: 1, opponentID: 2, status: StatusActive}
	winnerID, err := d.Concede(1)
	if err != nil {
		t.Fatalf("Concede() неожиданно вернул ошибку: %v", err)
	}
	if winnerID != 2 {
		t.Errorf("winnerID = %d, ожидали 2 (второй участник)", winnerID)
	}
	if d.status != StatusFinished {
		t.Errorf("status = %v, ожидали finished", d.status)
	}
}

func TestConcedeRejectsNonParticipant(t *testing.T) {
	d := &Duel{id: 1, challengerID: 1, opponentID: 2, status: StatusActive}
	if _, err := d.Concede(99); err == nil {
		t.Error("Concede() должен отклонить не-участника")
	}
}

func TestConcedeRejectsInactiveDuel(t *testing.T) {
	d := &Duel{id: 1, challengerID: 1, opponentID: 2, status: StatusPending}
	if _, err := d.Concede(1); err == nil {
		t.Error("Concede() должен отклонить неактивную дуэль")
	}
}

func TestExpireDoesNotTouchFinishedDuel(t *testing.T) {
	d := &Duel{status: StatusFinished, createdAt: time.Now().Add(-time.Hour)}
	if d.Expire(time.Now()) {
		t.Error("Expire() не должен трогать уже завершённую дуэль")
	}
	if d.status != StatusFinished {
		t.Error("status завершённой дуэли не должен меняться")
	}
}

// Проверяем, что apperr действительно используется для ошибок домена (а не
// голый errors.New) — от этого зависит корректный HTTP-код в HTTP-адаптере
// (см. platform/httpx.WriteError).
func TestDuelErrorsAreClassified(t *testing.T) {
	d := newTestDuel(t)
	err := d.Accept(stranger)
	if _, ok := apperr.As(err); !ok {
		t.Error("ошибка Accept() должна быть *apperr.Error для корректного HTTP-статуса")
	}
}
