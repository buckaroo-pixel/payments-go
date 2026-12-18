package domain

import (
	"testing"
	"time"
)

func d(y int, m time.Month, day, h int) time.Time { return time.Date(y, m, day, h, 0, 0, 0, time.UTC) }

func TestPeriodBoundaries(t *testing.T) {
	p := PeriodOf(d(2026, time.September, 30, 23))
	if !p.Time().Equal(d(2026, time.September, 1, 0)) || !p.EndsAt().Equal(d(2026, time.October, 1, 0)) {
		t.Fatalf("период: %v — %v", p.Time(), p.EndsAt())
	}
	if !PeriodOf(d(2026, time.December, 31, 12)).EndsAt().Equal(d(2027, time.January, 1, 0)) {
		t.Error("декабрь закрывается 1 января следующего года")
	}
}

func TestDaysLeft(t *testing.T) {
	p := PeriodOf(d(2026, time.September, 1, 0))
	if got := p.DaysLeft(d(2026, time.September, 29, 12)); got != 2 {
		t.Errorf("29 сентября в полдень — до границы 1.5 суток → 2, получили %d", got)
	}
	if got := p.DaysLeft(d(2026, time.September, 30, 23)); got != 1 {
		t.Errorf("последний час — 1 день, получили %d", got)
	}
	if got := p.DaysLeft(d(2026, time.October, 1, 0)); got != 0 {
		t.Errorf("после границы — 0, получили %d", got)
	}
}

func TestWeekStartIsMonday(t *testing.T) {
	// 2026-09-27 — воскресенье, неделя началась в понедельник 21-го.
	if got := WeekStart(d(2026, time.September, 27, 15)); !got.Equal(d(2026, time.September, 21, 0)) {
		t.Errorf("воскресенье: %v", got)
	}
	if got := WeekStart(d(2026, time.September, 21, 0)); !got.Equal(d(2026, time.September, 21, 0)) {
		t.Errorf("сам понедельник: %v", got)
	}
}

func TestRankStandingsOrderAndTieBreak(t *testing.T) {
	got := RankStandings([]LadderEntry{{UserID: 9, Points: 10}, {UserID: 2, Points: 30}, {UserID: 5, Points: 10}})
	want := []int64{2, 5, 9}
	for i, s := range got {
		if s.UserID != want[i] || s.Place != i+1 {
			t.Fatalf("место %d: user %d, ожидали %d", i+1, s.UserID, want[i])
		}
	}
}

func TestMovement(t *testing.T) {
	snap := map[int64]int{1: 5, 2: 1}
	if delta, ok := Movement(snap, 1, 3); !ok || delta != 2 {
		t.Errorf("с 5 на 3 — поднялся на 2: %d %v", delta, ok)
	}
	if delta, _ := Movement(snap, 2, 4); delta != -3 {
		t.Errorf("с 1 на 4 — опустился на 3: %d", delta)
	}
	if _, ok := Movement(snap, 7, 1); ok {
		t.Error("нового участника в снимке нет — движения нет")
	}
}
