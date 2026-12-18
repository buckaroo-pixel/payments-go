package domain

import (
	"testing"
	"time"
)

// Время дайджеста: ближайшие 08:00 по местному времени строго после «сейчас».
func TestNextDigestTime(t *testing.T) {
	msk, _ := time.LoadLocation("Europe/Moscow")
	at := func(h, m int) time.Time { return time.Date(2026, 10, 9, h, m, 0, 0, msk) }
	cases := []struct {
		now  time.Time
		want time.Time
	}{
		{at(6, 30), at(8, 0)},                                  // до восьми — сегодня
		{at(8, 0), time.Date(2026, 10, 10, 8, 0, 0, 0, msk)},   // ровно восемь — уже завтра
		{at(23, 59), time.Date(2026, 10, 10, 8, 0, 0, 0, msk)}, // вечером — завтра
	}
	for _, c := range cases {
		if got := NextDigestTime(c.now.UTC(), "Europe/Moscow"); !got.Equal(c.want) {
			t.Errorf("now=%v: %v, want %v", c.now, got, c.want)
		}
	}
	// Другой пояс: в 04:00 UTC в Алма-Ате (UTC+5) уже 09:00 — следующий дайджест завтра в 08:00 по Алма-Ате.
	alm, _ := time.LoadLocation("Asia/Almaty")
	got := NextDigestTime(time.Date(2026, 10, 9, 4, 0, 0, 0, time.UTC), "Asia/Almaty")
	if want := time.Date(2026, 10, 10, 8, 0, 0, 0, alm); !got.Equal(want) {
		t.Errorf("Алма-Ата: %v, want %v", got, want)
	}
	// Неизвестный пояс заменяется поясом по умолчанию.
	if got := NextDigestTime(at(6, 0).UTC(), "Nowhere/Land"); !got.Equal(at(8, 0)) {
		t.Errorf("запасной пояс: %v", got)
	}
	if !ValidTimezone("Europe/Moscow") || ValidTimezone("Nowhere/Land") || ValidTimezone("") || ValidTimezone("Local") {
		t.Error("проверка пояса")
	}
}
