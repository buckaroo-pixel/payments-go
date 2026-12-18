package domain

import (
	"testing"
	"time"
)

func TestLadderUntilSumsOnlyEarlierEvents(t *testing.T) {
	events := []PointEvent{
		{UserID: 1, At: d(2026, time.September, 2, 10), Points: 5},
		{UserID: 1, At: d(2026, time.September, 3, 10), Points: 10},
		{UserID: 2, At: d(2026, time.September, 3, 12), Points: 2},
	}
	got := LadderUntil(events, d(2026, time.September, 3, 12))
	if len(got) != 1 || got[0].UserID != 1 || got[0].Points != 15 || got[0].Solved != 2 {
		t.Fatalf("событие ровно на границе не входит, остальные суммируются: %+v", got)
	}
}

func TestHoldTitleCountsConsecutiveDaysOfCurrentLeader(t *testing.T) {
	sep := PeriodOf(d(2026, time.September, 1, 0))
	events := []PointEvent{
		{UserID: 2, At: d(2026, time.September, 2, 9), Points: 10}, // 2-го и 3-го впереди user 2
		{UserID: 1, At: d(2026, time.September, 4, 9), Points: 20}, // с 4-го — user 1
		{UserID: 2, At: d(2026, time.September, 6, 9), Points: 5},  // 15 < 20, лидер не меняется
	}
	now := d(2026, time.September, 7, 15)
	hold, ok := HoldTitle(events, sep, now)
	if !ok {
		t.Fatal("лидер есть")
	}
	// 4, 5, 6 и сегодняшнее 7-е — четыре суток подряд.
	if hold.UserID != 1 || hold.Days != 4 {
		t.Fatalf("ожидали user 1, 4 дня; получили %+v", hold)
	}
}

func TestHoldTitleTakenTodayIsOneDay(t *testing.T) {
	sep := PeriodOf(d(2026, time.September, 1, 0))
	events := []PointEvent{
		{UserID: 2, At: d(2026, time.September, 1, 9), Points: 10},
		{UserID: 1, At: d(2026, time.September, 10, 8), Points: 20},
	}
	hold, ok := HoldTitle(events, sep, d(2026, time.September, 10, 9))
	if !ok || hold.UserID != 1 || hold.Days != 1 {
		t.Fatalf("титул взят сегодня — 1 день, получили %+v", hold)
	}
}

func TestHoldTitleStopsAtSeasonStart(t *testing.T) {
	sep := PeriodOf(d(2026, time.September, 1, 0))
	events := []PointEvent{{UserID: 3, At: d(2026, time.September, 1, 0), Points: 2}}
	hold, ok := HoldTitle(events, sep, d(2026, time.September, 5, 12))
	// 1, 2, 3, 4, 5 сентября — дальше начала сезона серия не уходит.
	if !ok || hold.UserID != 3 || hold.Days != 5 {
		t.Fatalf("ожидали 5 дней с начала сезона, получили %+v", hold)
	}
}

func TestHoldTitleTieKeepsLowerIDAsInLadder(t *testing.T) {
	sep := PeriodOf(d(2026, time.September, 1, 0))
	events := []PointEvent{
		{UserID: 7, At: d(2026, time.September, 2, 9), Points: 10},
		{UserID: 4, At: d(2026, time.September, 3, 9), Points: 10}, // равенство — выше меньший id
	}
	hold, _ := HoldTitle(events, sep, d(2026, time.September, 3, 20))
	if hold.UserID != 4 || hold.Days != 1 {
		t.Fatalf("при равенстве очков лидер — меньший id, как в RankStandings: %+v", hold)
	}
}

func TestHoldTitleEmptySeason(t *testing.T) {
	if _, ok := HoldTitle(nil, PeriodOf(d(2026, time.September, 1, 0)), d(2026, time.September, 9, 0)); ok {
		t.Fatal("пустой сезон — титула нет")
	}
}
