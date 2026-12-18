package bridge

import (
	"context"
	"time"

	duelsport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/duels/application/port"
	duelsquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/duels/application/query"
	seasonsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/seasons/domain"
	submissionsquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/submissions/application/query"
	usersquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/users/application/query"
)

// SeasonsLadder — лестница очков "как было" из submissions.
type SeasonsLadder struct{ q *submissionsquery.Service }

func NewSeasonsLadder(q *submissionsquery.Service) *SeasonsLadder { return &SeasonsLadder{q: q} }

func (l *SeasonsLadder) LadderAsOf(ctx context.Context, cutoff time.Time) ([]seasonsdomain.LadderEntry, error) {
	entries, err := l.q.LadderAsOf(ctx, cutoff)
	return convertLadder(entries, err)
}

func (l *SeasonsLadder) LadderBetween(ctx context.Context, from, to time.Time) ([]seasonsdomain.LadderEntry, error) {
	entries, err := l.q.LadderBetween(ctx, from, to)
	return convertLadder(entries, err)
}

func (l *SeasonsLadder) PointEventsBetween(ctx context.Context, from, to time.Time) ([]seasonsdomain.PointEvent, error) {
	events, err := l.q.PointEventsBetween(ctx, from, to)
	if err != nil {
		return nil, err
	}
	out := make([]seasonsdomain.PointEvent, len(events))
	for i, e := range events {
		out[i] = seasonsdomain.PointEvent{UserID: e.UserID, At: e.At, Points: e.Points}
	}
	return out, nil
}

// SeasonsElo — лестница Эло из duels для недельного снимка: рейтинг
// кладётся в Points, Solved не используется.
type SeasonsElo struct{ q *duelsquery.Service }

func NewSeasonsElo(q *duelsquery.Service) *SeasonsElo { return &SeasonsElo{q: q} }

func (e *SeasonsElo) EloLadder(ctx context.Context) ([]seasonsdomain.LadderEntry, error) {
	return convertRatings(e.q.ListRatings(ctx, nil))
}

func (e *SeasonsElo) EloLadderAsOf(ctx context.Context, cutoff time.Time) ([]seasonsdomain.LadderEntry, error) {
	return convertRatings(e.q.RatingsAsOf(ctx, cutoff))
}

func convertRatings(entries []duelsport.RatingEntry, err error) ([]seasonsdomain.LadderEntry, error) {
	if err != nil {
		return nil, err
	}
	out := make([]seasonsdomain.LadderEntry, len(entries))
	for i, r := range entries {
		out[i] = seasonsdomain.LadderEntry{UserID: r.UserID, Points: r.Rating}
	}
	return out, nil
}

func convertLadder(entries []submissionsquery.LadderEntry, err error) ([]seasonsdomain.LadderEntry, error) {
	if err != nil {
		return nil, err
	}
	out := make([]seasonsdomain.LadderEntry, len(entries))
	for i, e := range entries {
		out[i] = seasonsdomain.LadderEntry{UserID: e.UserID, Points: e.Points, Solved: e.Solved}
	}
	return out, nil
}

type SeasonsUsers struct{ q *usersquery.Service }

func NewSeasonsUsers(q *usersquery.Service) *SeasonsUsers { return &SeasonsUsers{q: q} }

func (u *SeasonsUsers) Nicknames(ctx context.Context, ids []int64) (map[int64]string, error) {
	out := make(map[int64]string, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	list, err := u.q.GetMany(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, usr := range list {
		out[usr.ID()] = usr.Nickname()
	}
	return out, nil
}
