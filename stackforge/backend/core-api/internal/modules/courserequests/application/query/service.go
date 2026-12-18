// Package query — списки заявок с названием курса, потока и никами.
package query

import (
	"context"
	"time"

	crport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/courserequests/application/port"
	crdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/courserequests/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
)

type View struct {
	ID          int64
	GroupID     int64
	GroupName   string
	CourseID    int64
	CourseTitle string
	Author      string
	Body        string
	State       string
	ClaimedBy   string
	CreatedAt   time.Time
}

type Service struct {
	repo    crport.Repository
	groups  crport.GroupReader
	courses crport.CourseReader
	users   crport.UserReader
}

func NewService(repo crport.Repository, groups crport.GroupReader, courses crport.CourseReader, users crport.UserReader) *Service {
	return &Service{repo: repo, groups: groups, courses: courses, users: users}
}

// ListAll — для admin: страница заявок всех потоков, свежие сверху, и их
// общее число; state пустой — все состояния.
func (s *Service) ListAll(ctx context.Context, state crdomain.State, limit int, cursor int64) ([]View, int, error) {
	if state != "" && !state.Valid() {
		return nil, 0, apperr.Invalid("неизвестное состояние заявки")
	}
	return s.page(ctx, state, 0, limit, cursor)
}

// ListByGroup — страница заявок потока (тот же порядок и фильтр state);
// чужой поток teacher не видит.
func (s *Service) ListByGroup(ctx context.Context, actorID int64, actorIsAdmin bool, groupID int64, state crdomain.State, limit int, cursor int64) ([]View, int, error) {
	if state != "" && !state.Valid() {
		return nil, 0, apperr.Invalid("неизвестное состояние заявки")
	}
	g, err := s.groups.Get(ctx, groupID)
	if err != nil {
		return nil, 0, err
	}
	if g == nil {
		return nil, 0, apperr.NotFound("поток не найден")
	}
	if !actorIsAdmin && g.OwnerID != actorID {
		return nil, 0, apperr.Forbidden("это не ваш поток")
	}
	return s.page(ctx, state, groupID, limit, cursor)
}

func (s *Service) page(ctx context.Context, state crdomain.State, groupID int64, limit int, cursor int64) ([]View, int, error) {
	list, total, err := s.repo.List(ctx, state, groupID, limit, cursor)
	if err != nil {
		return nil, 0, err
	}
	views, err := s.views(ctx, list)
	return views, total, err
}

func (s *Service) views(ctx context.Context, list []*crdomain.CourseRequest) ([]View, error) {
	out := make([]View, 0, len(list))
	for _, r := range list {
		v := View{ID: r.ID(), GroupID: r.GroupID(), CourseID: r.CourseID(), Body: r.Body(), State: string(r.State()), CreatedAt: r.CreatedAt()}
		var err error
		if g, gerr := s.groups.Get(ctx, r.GroupID()); gerr == nil && g != nil {
			v.GroupName = g.Name
		}
		if v.CourseTitle, err = s.courses.Title(ctx, r.CourseID()); err != nil {
			return nil, err
		}
		if v.Author, err = s.users.Nickname(ctx, r.AuthorID()); err != nil {
			return nil, err
		}
		if r.ClaimedBy() != nil {
			if v.ClaimedBy, err = s.users.Nickname(ctx, *r.ClaimedBy()); err != nil {
				return nil, err
			}
		}
		out = append(out, v)
	}
	return out, nil
}
