package domain

import "time"

// Ladder — лестница, место в которой снимается недельным снимком: очки
// додзё или рейтинг Эло дуэлей. Механизм снимка у обеих один (понедельник
// 00:00 UTC, лениво на первом чтении недели), различается только источник.
type Ladder string

const (
	LadderDojo Ladder = "dojo"
	LadderElo  Ladder = "elo"
)

// PointEvent — задача, впервые пройденная внутри окна сезона: кто, когда и
// сколько очков додзё она принесла. Из этих событий складывается лестница
// сезона на любой момент внутри месяца.
type PointEvent struct {
	UserID int64
	At     time.Time
	Points int
}

// LadderUntil — лестница сезона по событиям строго раньше until (очки
// суммируются, решённые считаются штуками), ещё без мест.
func LadderUntil(events []PointEvent, until time.Time) []LadderEntry {
	byUser := map[int64]*LadderEntry{}
	order := []int64{}
	for _, e := range events {
		if !e.At.Before(until) {
			continue
		}
		entry, ok := byUser[e.UserID]
		if !ok {
			entry = &LadderEntry{UserID: e.UserID}
			byUser[e.UserID] = entry
			order = append(order, e.UserID)
		}
		entry.Points += e.Points
		entry.Solved++
	}
	out := make([]LadderEntry, len(order))
	for i, id := range order {
		out[i] = *byUser[id]
	}
	return out
}

// TitleHold — держатель титула сезона (верх лестницы сезона сейчас) и
// сколько календарных суток UTC подряд, считая сегодняшние, он был верхом.
type TitleHold struct {
	UserID int64
	Days   int
}

// HoldTitle — верх лестницы сезона на момент now и длина его текущей
// серии. Сутки считаются за ним, если на их конец (для сегодняшних — на
// now) он первый по тем же правилам, что и RankStandings. Серия идёт назад
// от сегодня и обрывается на первых сутках, в конце которых первым был
// кто-то другой или лестница была пуста; дальше начала сезона не уходит.
// ok=false — в сезоне ещё никто ничего не заработал.
func HoldTitle(events []PointEvent, period Period, now time.Time) (TitleHold, bool) {
	now = now.UTC()
	current, ok := leaderUntil(events, now.Add(time.Nanosecond))
	if !ok {
		return TitleHold{}, false
	}
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	days := 1
	for end := today; end.After(period.Time()); end = end.AddDate(0, 0, -1) {
		leader, ok := leaderUntil(events, end)
		if !ok || leader != current {
			break
		}
		days++
	}
	return TitleHold{UserID: current, Days: days}, true
}

func leaderUntil(events []PointEvent, until time.Time) (int64, bool) {
	standings := RankStandings(LadderUntil(events, until))
	if len(standings) == 0 {
		return 0, false
	}
	return standings[0].UserID, true
}
