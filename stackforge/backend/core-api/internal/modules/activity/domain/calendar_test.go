package domain

import (
	"testing"
	"time"
)

func TestCalendarStartIsMondayYearAgo(t *testing.T) {
	today := time.Date(2026, 10, 1, 15, 0, 0, 0, time.UTC) // четверг
	start := CalendarStart(today)
	if start.Weekday() != time.Monday {
		t.Fatalf("начало окна — %v, ожидался понедельник", start.Weekday())
	}
	if want := time.Date(2025, 9, 29, 0, 0, 0, 0, time.UTC); !start.Equal(want) {
		t.Errorf("CalendarStart = %v, want %v", start, want)
	}
	cal := BuildCalendar(nil, today)
	if got, want := len(cal.Days), (CalendarWeeks-1)*7+4; got != want {
		t.Errorf("дней в окне %d, want %d (52 полные недели и пн–чт)", got, want)
	}
}

func TestBuildCalendarStreaksAndLevels(t *testing.T) {
	today := time.Date(2026, 10, 1, 9, 0, 0, 0, time.UTC)
	counts := map[string]int{
		"2026-09-20": 1, "2026-09-21": 2, "2026-09-22": 7, // серия из трёх
		"2026-09-29": 1, "2026-09-30": 4, // текущая: сегодня пусто, считается по вчера
	}
	cal := BuildCalendar(counts, today)
	if cal.Total != 15 {
		t.Errorf("Total = %d, want 15", cal.Total)
	}
	if cal.CurrentStreak != 2 {
		t.Errorf("CurrentStreak = %d, want 2", cal.CurrentStreak)
	}
	if cal.LongestStreak != 3 {
		t.Errorf("LongestStreak = %d, want 3", cal.LongestStreak)
	}
	levels := map[int]int{0: 0, 1: 1, 2: 2, 3: 2, 4: 3, 5: 3, 6: 4, 40: 4}
	for n, want := range levels {
		if got := CalendarLevel(n); got != want {
			t.Errorf("CalendarLevel(%d) = %d, want %d", n, got, want)
		}
	}
	counts["2026-09-29"], counts["2026-09-30"] = 0, 0
	if cal := BuildCalendar(counts, today); cal.CurrentStreak != 0 {
		t.Errorf("без вчера и сегодня серии нет, получено %d", cal.CurrentStreak)
	}
}

func TestBuildYearCalendarAlignsMonthsToMondayWeeks(t *testing.T) {
	today := time.Date(2026, 10, 1, 9, 0, 0, 0, time.UTC)
	cal := BuildYearCalendar(map[string]int{"2026-01-01": 2, "2025-12-31": 9}, 2026, today)
	if got, want := cal.Days[0].Date, time.Date(2025, 12, 29, 0, 0, 0, 0, time.UTC); !got.Equal(want) {
		t.Fatalf("первая клетка = %v, want %v", got, want)
	}
	if cal.Days[0].Date.Weekday() != time.Monday {
		t.Fatalf("первая клетка должна быть понедельником")
	}
	if cal.Total != 2 {
		t.Fatalf("Total = %d, событие соседнего года не должно учитываться", cal.Total)
	}
	if got := cal.Days[len(cal.Days)-1].Date; !got.Equal(time.Date(2027, 1, 3, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("текущий год должен показываться целиком до конца последней недели, получили %v", got)
	}
	if got := len(cal.Days); got != 53*7 {
		t.Fatalf("ожидалось 53 полных недели, получили %d дней", got)
	}
}
