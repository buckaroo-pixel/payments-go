package domain

import "testing"

func intPtr(v int) *int { return &v }

func TestLevelDistanceKyuTier(t *testing.T) {
	if d := LevelDistance(5, nil, intPtr(5), nil); d != 0 {
		t.Errorf("дистанция на своём кю = %d, ожидали 0", d)
	}
	if d := LevelDistance(5, nil, intPtr(8), nil); d != 3 {
		t.Errorf("дистанция = %d, ожидали 3", d)
	}
	if d := LevelDistance(5, nil, intPtr(2), nil); d != 3 {
		t.Errorf("дистанция (в другую сторону) = %d, ожидали 3", d)
	}
}

func TestLevelDistanceDanTierWithoutDan(t *testing.T) {
	if d := LevelDistance(1, nil, nil, intPtr(1)); d != unreachableDistance {
		t.Errorf("дистанция без дана = %d, ожидали большое число (недостижимо)", d)
	}
}

func TestLevelDistanceDanTierWithDan(t *testing.T) {
	if d := LevelDistance(1, intPtr(3), nil, intPtr(3)); d != 0 {
		t.Errorf("дистанция на своём дане = %d, ожидали 0", d)
	}
	if d := LevelDistance(1, intPtr(3), nil, intPtr(5)); d != 2 {
		t.Errorf("дистанция = %d, ожидали 2", d)
	}
}

func TestAvailableKyuTier(t *testing.T) {
	// kyu-tier доступен, если taskKyuTier >= userKyu (кю считается вниз).
	if !Available(5, nil, intPtr(5), nil) {
		t.Error("kyu_tier == userKyu должен быть доступен")
	}
	if !Available(5, nil, intPtr(8), nil) {
		t.Error("kyu_tier ниже (число больше) userKyu должен быть доступен")
	}
	if Available(5, nil, intPtr(3), nil) {
		t.Error("kyu_tier выше (число меньше) userKyu не должен быть доступен")
	}
}

func TestAvailableDanTierWithoutDan(t *testing.T) {
	// На 1 кю, но без дана — dan-tier задачи недоступны.
	if Available(1, nil, nil, intPtr(1)) {
		t.Error("dan-tier без дана у пользователя не должен быть доступен")
	}
}

func TestAvailableDanTierBelowTopKyu(t *testing.T) {
	// Дан есть, но кю-лестница не пройдена целиком — dan-tier недоступен:
	// дан не открывает задачи сам по себе, это независимая ось.
	if Available(3, intPtr(2), nil, intPtr(1)) {
		t.Error("dan-tier не должен быть доступен, пока userKyu != 1, даже если дан уже есть")
	}
}

func TestAvailableDanTierByOwnStep(t *testing.T) {
	if !Available(1, intPtr(3), nil, intPtr(3)) {
		t.Error("dan_tier == userDan на 1 кю должен быть доступен")
	}
	if !Available(1, intPtr(3), nil, intPtr(1)) {
		t.Error("dan_tier ниже userDan на 1 кю должен быть доступен")
	}
	if Available(1, intPtr(3), nil, intPtr(5)) {
		t.Error("dan_tier выше userDan не должен быть доступен, даже на 1 кю")
	}
}

func TestForPointsZero(t *testing.T) {
	r := ForPoints(0)
	if r.Kyu != 10 {
		t.Errorf("Kyu = %d, ожидали 10 (нижняя ступень) при 0 очков", r.Kyu)
	}
	if r.NextThreshold != 10 {
		t.Errorf("NextThreshold = %d, ожидали порог 9 кю (10)", r.NextThreshold)
	}
}

func TestForPointsExactThresholdBoundary(t *testing.T) {
	// Ровно на пороге — уже следующая ступень, не предыдущая (>= в ForPoints).
	r := ForPoints(620)
	if r.Kyu != 1 {
		t.Errorf("Kyu = %d, ожидали 1 ровно на пороге 620", r.Kyu)
	}

	rBelow := ForPoints(619)
	if rBelow.Kyu != 2 {
		t.Errorf("Kyu = %d, ожидали 2 на очко ниже порога 1 кю", rBelow.Kyu)
	}
}

func TestForPointsTopHasNoNextThreshold(t *testing.T) {
	r := ForPoints(10_000)
	if r.Kyu != 1 {
		t.Errorf("Kyu = %d, ожидали 1 на вершине лестницы", r.Kyu)
	}
	if r.NextThreshold != 0 {
		t.Errorf("NextThreshold = %d, ожидали 0 — дальше только дан, которого пока нет", r.NextThreshold)
	}
}

func TestForPointsMonotonicAcrossLadder(t *testing.T) {
	thresholds := []int{0, 10, 25, 50, 90, 150, 230, 330, 460, 620}
	prevKyu := 11 // хуже самой низкой ступени
	for _, points := range thresholds {
		r := ForPoints(points)
		if r.Kyu >= prevKyu {
			t.Errorf("на %d очков Kyu=%d не лучше предыдущей ступени (%d) — лестница должна строго возрастать", points, r.Kyu, prevKyu)
		}
		prevKyu = r.Kyu
	}
}

func TestForPointsNegativeFallsToBottom(t *testing.T) {
	// Очков додзё отрицательными не бывает в реальности, но ForPoints не
	// должен паниковать на "невозможном" вводе — просто нижняя ступень.
	r := ForPoints(-5)
	if r.Kyu != 10 {
		t.Errorf("Kyu = %d, ожидали 10 для отрицательных очков", r.Kyu)
	}
}

func TestDanForRatingBelowFirstDanNotOK(t *testing.T) {
	// Стартовый рейтинг 1000 (см. duels) — ниже порога 1-го дана.
	if _, ok := DanForRating(1000); ok {
		t.Error("DanForRating(1000) = ok, ожидали ok=false — дан ещё не получен")
	}
}

func TestDanForRatingExactThresholdBoundary(t *testing.T) {
	d, ok := DanForRating(1100)
	if !ok || d.Dan != 1 {
		t.Errorf("DanForRating(1100) = %+v, ok=%v, ожидали 1-й дан ровно на пороге", d, ok)
	}

	if _, ok := DanForRating(1099); ok {
		t.Error("DanForRating(1099) = ok, ожидали ok=false — на очко ниже порога 1-го дана")
	}
}

func TestDanForRatingTopHasNoNextThreshold(t *testing.T) {
	d, ok := DanForRating(10_000)
	if !ok || d.Dan != 7 {
		t.Errorf("DanForRating(10000) = %+v, ok=%v, ожидали 7-й дан на вершине лестницы", d, ok)
	}
	if d.NextThreshold != 0 {
		t.Errorf("NextThreshold = %d, ожидали 0 на вершине дан-лестницы", d.NextThreshold)
	}
}

func TestDanForRatingMonotonicAcrossLadder(t *testing.T) {
	thresholds := []int{1100, 1200, 1300, 1450, 1600, 1800, 2000}
	prevDan := 0 // хуже самого первого дана
	for _, rating := range thresholds {
		d, ok := DanForRating(rating)
		if !ok {
			t.Fatalf("DanForRating(%d) = ok=false, ожидали ok=true", rating)
		}
		if d.Dan <= prevDan {
			t.Errorf("на рейтинге %d Dan=%d не лучше предыдущей ступени (%d) — лестница должна строго возрастать", rating, d.Dan, prevDan)
		}
		prevDan = d.Dan
	}
}
