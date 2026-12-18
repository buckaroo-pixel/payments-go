// Package domain — сезон додзё (Волна 2, Блок 10): календарный месяц (UTC),
// лестница сезона — очки, ЗАРАБОТАННЫЕ внутри месяца (задачи, впервые
// пройденные в окне), победитель — её верх на закрытии. Карьерная сумма и
// ранги (см. rank) сезоном не обнуляются и не меняются.
package domain

import (
	"sort"
	"time"
)

// Period — первый день месяца, 00:00 UTC.
type Period time.Time

func PeriodOf(t time.Time) Period {
	u := t.UTC()
	return Period(time.Date(u.Year(), u.Month(), 1, 0, 0, 0, 0, time.UTC))
}

func (p Period) Time() time.Time { return time.Time(p) }
func (p Period) Next() Period    { return Period(time.Time(p).AddDate(0, 1, 0)) }

// EndsAt — момент закрытия: начало следующего месяца.
func (p Period) EndsAt() time.Time { return p.Next().Time() }

// DaysLeft — сколько целых суток осталось до закрытия на момент now
// (последние сутки считаются как 1, после границы — 0).
func (p Period) DaysLeft(now time.Time) int {
	left := p.EndsAt().Sub(now.UTC())
	if left <= 0 {
		return 0
	}
	return int((left + 24*time.Hour - 1) / (24 * time.Hour))
}

// WeekStart — понедельник 00:00 UTC недели, в которую попадает t.
func WeekStart(t time.Time) time.Time {
	u := t.UTC()
	day := time.Date(u.Year(), u.Month(), u.Day(), 0, 0, 0, 0, time.UTC)
	offset := (int(day.Weekday()) + 6) % 7 // понедельник = 0
	return day.AddDate(0, 0, -offset)
}

type Season struct {
	ID       int64
	Period   Period
	ClosedAt *time.Time
	WinnerID *int64
}

// LadderEntry — сырая строка лестницы, ещё без мест.
type LadderEntry struct {
	UserID int64
	Points int
	Solved int
}

type Standing struct {
	UserID int64
	Place  int
	Points int
	Solved int
}

// RankStandings расставляет места: очки по убыванию, при равенстве — меньший
// id выше (тот же порядок, что у лестницы в /leaderboard/dojo, иначе места
// сезона и лидерборда расходились бы).
func RankStandings(entries []LadderEntry) []Standing {
	sorted := append([]LadderEntry(nil), entries...)
	sort.SliceStable(sorted, func(i, j int) bool {
		if sorted[i].Points != sorted[j].Points {
			return sorted[i].Points > sorted[j].Points
		}
		return sorted[i].UserID < sorted[j].UserID
	})
	out := make([]Standing, len(sorted))
	for i, e := range sorted {
		out[i] = Standing{UserID: e.UserID, Place: i + 1, Points: e.Points, Solved: e.Solved}
	}
	return out
}

// Movement — сдвиг места за неделю: положительное — поднялся. ok=false,
// если пользователя не было в опорном снимке (нечего сравнивать).
func Movement(snapshotPlace map[int64]int, userID int64, currentPlace int) (delta int, ok bool) {
	was, found := snapshotPlace[userID]
	if !found {
		return 0, false
	}
	return was - currentPlace, true
}
