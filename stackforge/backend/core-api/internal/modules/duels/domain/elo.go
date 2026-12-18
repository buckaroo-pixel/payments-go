package domain

import "math"

// kFactor — обычное значение для не-профессиональных рейтингов (FIDE
// использует его же для новых игроков).
const kFactor = 32

// EloDelta — на сколько поднимется рейтинг победителя при обычной формуле
// Эло; проигравший теряет ровно столько же. Не симметрична относительно
// участников: EloDelta(a, b) и EloDelta(b, a) — разные числа (см. Волна 2,
// Блок 1, плитка "ставка Эло" — обе стороны нужно считать по отдельности).
// Единственный источник этой формулы в модуле — раньше она дублировалась
// бы между application/command (обычная победа) и application/query
// (истечение таймера, см. package doc там).
func EloDelta(winnerRating, loserRating int) int {
	expectedWinner := 1.0 / (1.0 + math.Pow(10, float64(loserRating-winnerRating)/400))
	return int(math.Round(kFactor * (1 - expectedWinner)))
}
