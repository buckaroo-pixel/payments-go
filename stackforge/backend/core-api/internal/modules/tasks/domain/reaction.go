package domain

import "gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"

// Reaction — оценка задачи пользователем: «нравится», «не нравится» или
// ничего; одна на пару (пользователь, задача), новая заменяет прежнюю.
// Наружу уходит только число «нравится» и собственная оценка — число «не
// нравится» не показывается нигде (оно сигнал авторам, а не рейтинг).
type Reaction string

const (
	ReactionNone    Reaction = ""
	ReactionLike    Reaction = "like"
	ReactionDislike Reaction = "dislike"
)

// ParseReaction — null/пусто снимает оценку; остальное — like/dislike.
func ParseReaction(v *string) (Reaction, error) {
	if v == nil || *v == "" {
		return ReactionNone, nil
	}
	switch r := Reaction(*v); r {
	case ReactionLike, ReactionDislike:
		return r, nil
	default:
		return ReactionNone, apperr.Invalid("оценка должна быть like, dislike или null")
	}
}

// ReactionSummary — то, что видит пользователь об оценках задачи.
type ReactionSummary struct {
	LikeCount int
	Mine      Reaction
}

// SimilarLimit — сколько похожих задач показывать на странице задачи.
const SimilarLimit = 5

// SimilarTierWindow — «рядом по тиру»: разница уровней не больше этой.
const SimilarTierWindow = 2

// TierLevel — тир задачи на единой шкале: 10 кю → 0 … 1 кю → 9, 1 дан →
// 10 … 7 дан → 16 (та же лестница, что у ранга). nil — тир не задан. Тот же
// расчёт повторён в SQL похожих задач (adapters/out/postgres, Similar).
func TierLevel(kyu, dan *int) *int {
	switch {
	case kyu != nil:
		v := 10 - *kyu
		return &v
	case dan != nil:
		v := 9 + *dan
		return &v
	default:
		return nil
	}
}
