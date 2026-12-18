package domain

import "time"

// CalendarWeeks — сколько недель показывает календарь активности профиля
// (как у GitHub: год, выровненный по неделям).
const CalendarWeeks = 53

// CalendarDay — один день календаря: число событий ленты и уровень
// заливки 0–4 (CalendarLevel).
type CalendarDay struct {
	Date  time.Time
	Count int
	Level int
}

// Calendar — календарь активности за CalendarWeeks недель: дни подряд с
// понедельника самой ранней недели по сегодня включительно (последняя
// неделя неполная), всего событий за окно, текущая и самая длинная серия
// дней подряд внутри окна. Дни — по UTC, как и сезоны.
type Calendar struct {
	Days          []CalendarDay
	Total         int
	CurrentStreak int
	LongestStreak int
}

// CalendarStart — понедельник, с которого начинается окно календаря для
// today (UTC): начало текущей недели минус CalendarWeeks-1 недель.
func CalendarStart(today time.Time) time.Time {
	d := truncateDay(today)
	weekday := (int(d.Weekday()) + 6) % 7 // понедельник — 0
	return d.AddDate(0, 0, -weekday-7*(CalendarWeeks-1))
}

// YearRange — точные границы выбранного календарного года по UTC. Запрос
// к БД не захватывает дни соседних лет, которые нужны только как пустые
// клетки для выравнивания первой и последней недели.
func YearRange(year int) (time.Time, time.Time) {
	from := time.Date(year, time.January, 1, 0, 0, 0, 0, time.UTC)
	return from, from.AddDate(1, 0, 0)
}

// CalendarLevel — уровень заливки клетки по числу событий за день:
// 0 — ничего, 1 — одно, 2 — два-три, 3 — четыре-пять, 4 — шесть и больше.
// Пороги фиксированные, а не от максимума пользователя: одинаковый цвет
// значит одинаковую нагрузку на любом профиле.
func CalendarLevel(count int) int {
	switch {
	case count <= 0:
		return 0
	case count == 1:
		return 1
	case count <= 3:
		return 2
	case count <= 5:
		return 3
	default:
		return 4
	}
}

// BuildCalendar собирает календарь из числа событий по дням (ключ —
// "2006-01-02" по UTC). Текущая серия, как и Streak ленты, не обрывается,
// пока сегодня ещё ничего не было: считается по вчера.
func BuildCalendar(counts map[string]int, today time.Time) Calendar {
	start := CalendarStart(today)
	end := truncateDay(today)
	cal := Calendar{Days: make([]CalendarDay, 0, CalendarWeeks*7)}
	run := 0
	for d := start; !d.After(end); d = d.AddDate(0, 0, 1) {
		n := counts[d.Format("2006-01-02")]
		cal.Days = append(cal.Days, CalendarDay{Date: d, Count: n, Level: CalendarLevel(n)})
		cal.Total += n
		if n > 0 {
			run++
			cal.LongestStreak = max(cal.LongestStreak, run)
		} else {
			run = 0
		}
	}
	last := len(cal.Days) - 1
	if cal.Days[last].Count == 0 {
		last--
	}
	for i := last; i >= 0 && cal.Days[i].Count > 0; i-- {
		cal.CurrentStreak++
	}
	return cal
}

// BuildYearCalendar строит весь календарный год, выровненный по полным
// неделям с понедельника по воскресенье. Будущие дни текущего года тоже
// присутствуют пустыми клетками: сетка не меняет ширину в течение года.
func BuildYearCalendar(counts map[string]int, year int, today time.Time) Calendar {
	from, until := YearRange(year)
	start := from.AddDate(0, 0, -((int(from.Weekday()) + 6) % 7))
	yearEnd := until.AddDate(0, 0, -1)
	end := yearEnd.AddDate(0, 0, 6-((int(yearEnd.Weekday())+6)%7))
	utcToday := truncateDay(today)

	cal := Calendar{Days: make([]CalendarDay, 0, 53*7)}
	run := 0
	for d := start; !d.After(end); d = d.AddDate(0, 0, 1) {
		n := 0
		if !d.Before(from) && d.Before(until) && !d.After(utcToday) {
			n = counts[d.Format("2006-01-02")]
			cal.Total += n
			if n > 0 {
				run++
				cal.LongestStreak = max(cal.LongestStreak, run)
			} else {
				run = 0
			}
		}
		cal.Days = append(cal.Days, CalendarDay{Date: d, Count: n, Level: CalendarLevel(n)})
	}
	return cal
}

func truncateDay(t time.Time) time.Time {
	t = t.UTC()
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}
