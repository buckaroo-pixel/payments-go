package command

import (
	"context"
	"errors"
	"testing"

	submissionsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/submissions/domain"
)

var errFakeLookup = errors.New("duels недоступны")

func TestFormatCodeJudgeOutputAllPassed(t *testing.T) {
	got := formatCodeJudgeOutput(3, 3, nil, 0)
	want := "пройдено 3 из 3 тест-кейсов"
	if got != want {
		t.Errorf("formatCodeJudgeOutput() = %q, ожидали %q", got, want)
	}
}

func TestFormatCodeJudgeOutputWithVisibleFailures(t *testing.T) {
	got := formatCodeJudgeOutput(1, 3, []string{"тест 2: ожидали 4, получили 5"}, 0)
	want := "пройдено 1 из 3 тест-кейсов\nтест 2: ожидали 4, получили 5"
	if got != want {
		t.Errorf("formatCodeJudgeOutput() = %q, ожидали %q", got, want)
	}
}

func TestFormatCodeJudgeOutputHidesHiddenDetails(t *testing.T) {
	got := formatCodeJudgeOutput(1, 3, nil, 2)
	want := "пройдено 1 из 3 тест-кейсов\nне пройдено скрытых тест-кейсов: 2"
	if got != want {
		t.Errorf("formatCodeJudgeOutput() = %q, ожидали %q — детали скрытых кейсов не должны раскрываться", got, want)
	}
}

func TestFormatCodeJudgeOutputCombinesVisibleAndHidden(t *testing.T) {
	got := formatCodeJudgeOutput(0, 3, []string{"тест 1: провален"}, 1)
	want := "пройдено 0 из 3 тест-кейсов\nтест 1: провален\nне пройдено скрытых тест-кейсов: 1"
	if got != want {
		t.Errorf("formatCodeJudgeOutput() = %q, ожидали %q", got, want)
	}
}

// fakeActiveDuelFinder — без реального духа/orchestrator: Судью0 в dev-окружении
// нет, поэтому attachActiveDuel проверяется изолированно, не через
// SubmitCode целиком (см. Волна 2, Блок 1).
type fakeActiveDuelFinder struct {
	duelID *int64
	err    error
}

func (f *fakeActiveDuelFinder) FindActiveDuelID(context.Context, int64, int64) (*int64, error) {
	return f.duelID, f.err
}

func TestAttachActiveDuelSetsIDWhenFound(t *testing.T) {
	duelID := int64(42)
	s := &Service{activeDuels: &fakeActiveDuelFinder{duelID: &duelID}}
	sub := submissionsdomain.NewSubmission(1, 2, nil, false)

	s.attachActiveDuel(context.Background(), sub, 2, 1)

	if sub.DuelID() == nil || *sub.DuelID() != 42 {
		t.Errorf("DuelID() = %v, ожидали *42", sub.DuelID())
	}
}

func TestAttachActiveDuelNoOpWhenNoActiveDuel(t *testing.T) {
	s := &Service{activeDuels: &fakeActiveDuelFinder{duelID: nil}}
	sub := submissionsdomain.NewSubmission(1, 2, nil, false)

	s.attachActiveDuel(context.Background(), sub, 2, 1)

	if sub.DuelID() != nil {
		t.Errorf("DuelID() = %v, ожидали nil — активной дуэли нет", *sub.DuelID())
	}
}

// TestAttachActiveDuelSwallowsLookupError — поиск активной дуэли не должен
// блокировать сдачу решения: если duels на секунду недоступны, сабмит всё
// равно должен пройти, просто без привязки (см. package doc attachActiveDuel).
func TestAttachActiveDuelSwallowsLookupError(t *testing.T) {
	s := &Service{activeDuels: &fakeActiveDuelFinder{err: errFakeLookup}}
	sub := submissionsdomain.NewSubmission(1, 2, nil, false)

	s.attachActiveDuel(context.Background(), sub, 2, 1)

	if sub.DuelID() != nil {
		t.Errorf("DuelID() = %v, ожидали nil при ошибке поиска", *sub.DuelID())
	}
}
