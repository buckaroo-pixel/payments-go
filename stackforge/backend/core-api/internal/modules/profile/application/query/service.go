// Package query — не отдельный bounded context со своим агрегатом, а
// композиция чтения поверх users+rank+duels для одного-единственного
// эндпоинта /me: профиль пользователя вместе с рангом додзё и рейтингом
// дуэлей. Ни один из трёх модулей не должен знать о двух других — вынести
// эту композицию в HTTP-адаптер верхнего уровня или в один из трёх модулей
// означало бы завести цикл (duels уже зависит от users), поэтому она живёт
// отдельно, как "read model" поверх узких портов на все три. Только query —
// /me не имеет своей команды на запись, поэтому у profile нет ни domain/,
// ни command/, ни adapters/out.
package query

import (
	"context"

	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/avatar"
	profileport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/profile/application/port"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
)

type Service struct {
	users      profileport.UserReader
	rank       profileport.RankReader
	duelRating profileport.DuelRatingReader
	dan        profileport.DanReader
	avatars    profileport.AvatarReader
}

func NewService(usersReader profileport.UserReader, rankReader profileport.RankReader, duelRating profileport.DuelRatingReader, danReader profileport.DanReader, avatars profileport.AvatarReader) *Service {
	return &Service{users: usersReader, rank: rankReader, duelRating: duelRating, dan: danReader, avatars: avatars}
}

// Profile — профиль текущего пользователя вместе с рангом додзё и рейтингом
// дуэлей (композиция для /me). Dan — nil, пока рейтинг дуэлей ниже 1-го дана
// (см. profileport.DanReader).
type Profile struct {
	User       *profileport.User
	Rank       profileport.Rank
	DuelRating int
	DuelWins   int
	DuelLosses int
	Dan        *profileport.Dan
	Avatar     avatar.Choice
	Belt       string
}

func (s *Service) Get(ctx context.Context, userID int64) (*Profile, error) {
	u, err := s.users.GetByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if u == nil {
		return nil, apperr.NotFound("пользователь не найден")
	}

	rk, err := s.rank.Get(ctx, userID)
	if err != nil {
		return nil, err
	}
	duelRating, err := s.duelRating.Rating(ctx, userID)
	if err != nil {
		return nil, err
	}
	wins, losses, err := s.duelRating.WinsLosses(ctx, userID)
	if err != nil {
		return nil, err
	}

	p := &Profile{User: u, Rank: rk, DuelRating: duelRating, DuelWins: wins, DuelLosses: losses}
	if dan, ok := s.dan.Dan(duelRating); ok {
		p.Dan = &dan
	}
	code, _, err := s.avatars.Avatar(ctx, userID)
	if err != nil {
		return nil, err
	}
	p.Avatar = avatar.Kabuto().Resolve(code, userID)
	p.Belt = s.belt(p.Rank, p.Dan)
	return p, nil
}

// GetByNickname — тот же профиль по нику (публичная страница
// /profiles/{nickname}); нет такого — NotFound.
func (s *Service) GetByNickname(ctx context.Context, nickname string) (*Profile, error) {
	u, err := s.users.GetByNickname(ctx, nickname)
	if err != nil {
		return nil, err
	}
	if u == nil {
		return nil, apperr.NotFound("пользователь не найден")
	}
	return s.Get(ctx, u.ID)
}

// Avatar — аватар пользователя для показа: выбор (или по умолчанию) и пояс
// по рангу. found=false — пользователя нет.
func (s *Service) Avatar(ctx context.Context, userID int64) (choice avatar.Choice, belt string, found bool, err error) {
	code, found, err := s.avatars.Avatar(ctx, userID)
	if err != nil || !found {
		return avatar.Choice{}, "", found, err
	}
	rk, err := s.rank.Get(ctx, userID)
	if err != nil {
		return avatar.Choice{}, "", false, err
	}
	rating, err := s.duelRating.Rating(ctx, userID)
	if err != nil {
		return avatar.Choice{}, "", false, err
	}
	var dan *profileport.Dan
	if d, ok := s.dan.Dan(rating); ok {
		dan = &d
	}
	return avatar.Kabuto().Resolve(code, userID), s.belt(rk, dan), true, nil
}

// belt — пояс рамки аватара: ступень дана, если он есть, иначе ступень кю.
func (s *Service) belt(rk profileport.Rank, dan *profileport.Dan) string {
	danVirtue := ""
	if dan != nil {
		danVirtue = dan.Virtue
	}
	return avatar.Kabuto().BeltFor(rk.Virtue, danVirtue)
}
