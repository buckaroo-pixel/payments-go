package bridge

import (
	"context"

	duelshttp "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/duels/adapters/in/http"
	profileport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/profile/application/port"
	rankquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/rank/application/query"
)

// ProfileRank — мост rank.query к profileport.RankReader.
type ProfileRank struct {
	q *rankquery.Service
}

func NewProfileRank(q *rankquery.Service) *ProfileRank { return &ProfileRank{q: q} }

func (r *ProfileRank) Get(ctx context.Context, userID int64) (profileport.Rank, error) {
	rk, err := r.q.Get(ctx, userID)
	if err != nil {
		return profileport.Rank{}, err
	}
	return profileport.Rank{Kyu: rk.Kyu, Points: rk.Points, Virtue: rk.Virtue, NextThreshold: rk.NextThreshold}, nil
}

// ProfileDan — мост rank.query к profileport.DanReader.
type ProfileDan struct {
	q *rankquery.Service
}

func NewProfileDan(q *rankquery.Service) *ProfileDan { return &ProfileDan{q: q} }

func (r *ProfileDan) Dan(rating int) (profileport.Dan, bool) {
	d, ok := r.q.Dan(rating)
	if !ok {
		return profileport.Dan{}, false
	}
	return profileport.Dan{Dan: d.Dan, Virtue: d.Virtue, NextThreshold: d.NextThreshold}, true
}

// DuelsDan — мост rank.query к duelshttp.DanReader (дан обеих сторон в
// комнате дуэли, см. duelshttp.roomView).
type DuelsDan struct {
	q *rankquery.Service
}

func NewDuelsDan(q *rankquery.Service) *DuelsDan { return &DuelsDan{q: q} }

func (r *DuelsDan) Dan(rating int) (duelshttp.Dan, bool) {
	d, ok := r.q.Dan(rating)
	if !ok {
		return duelshttp.Dan{}, false
	}
	return duelshttp.Dan{Dan: d.Dan, Virtue: d.Virtue}, true
}
