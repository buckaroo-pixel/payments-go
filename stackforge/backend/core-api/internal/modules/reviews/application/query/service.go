// Package query — операции reviews, которые только читают.
package query

import (
	"context"
	"math"
	"strings"
	"time"

	reviewsport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/reviews/application/port"
	reviewsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/reviews/domain"
)

type Service struct {
	repo  reviewsport.Repository
	users reviewsport.UserReader
}

func NewService(repo reviewsport.Repository, users reviewsport.UserReader) *Service {
	return &Service{repo: repo, users: users}
}

// ReviewView — отзыв вместе с автором, для показа.
type ReviewView struct {
	ID         int64
	UserID     int64
	AuthorName string
	Nickname   string
	Rating     int
	Body       string
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

// Page — страница отзывов курса.
type Page struct {
	Items      []ReviewView
	TotalCount int
	// NextCursor — id последнего отзыва страницы, если дальше есть ещё.
	NextCursor int64
	Summary    reviewsdomain.Summary
}

// List — страница отзывов курса (новые сверху) с авторами и сводкой.
func (s *Service) List(ctx context.Context, courseID int64, limit int, cursor int64) (*Page, error) {
	list, total, hasMore, err := s.repo.List(ctx, courseID, limit, cursor)
	if err != nil {
		return nil, err
	}
	summaries, err := s.Summaries(ctx, []int64{courseID})
	if err != nil {
		return nil, err
	}
	ids := make([]int64, len(list))
	for i, r := range list {
		ids[i] = r.UserID()
	}
	authors := map[int64]*reviewsport.User{}
	if len(ids) > 0 {
		users, err := s.users.GetMany(ctx, ids)
		if err != nil {
			return nil, err
		}
		for _, u := range users {
			authors[u.ID] = u
		}
	}
	page := &Page{Items: make([]ReviewView, 0, len(list)), TotalCount: total, Summary: summaries[courseID]}
	for _, r := range list {
		v := ReviewView{ID: r.ID(), UserID: r.UserID(), Rating: r.Rating(), Body: r.Body(), CreatedAt: r.CreatedAt(), UpdatedAt: r.UpdatedAt()}
		if u := authors[r.UserID()]; u != nil {
			v.Nickname = u.Nickname
			if name := strings.TrimSpace(u.FirstName + " " + u.LastName); name != "" {
				v.AuthorName = name
			}
		}
		page.Items = append(page.Items, v)
	}
	if hasMore && len(list) > 0 {
		page.NextCursor = list[len(list)-1].ID()
	}
	return page, nil
}

// Mine — отзыв самого пользователя о курсе (nil — не оставлял).
func (s *Service) Mine(ctx context.Context, userID, courseID int64) (*reviewsdomain.Review, error) {
	return s.repo.Find(ctx, courseID, userID)
}

// Summaries — сводка оценок курсов (витрина).
func (s *Service) Summaries(ctx context.Context, courseIDs []int64) (map[int64]reviewsdomain.Summary, error) {
	out, err := s.repo.Summaries(ctx, courseIDs)
	if err != nil {
		return nil, err
	}
	for id, sum := range out {
		sum.Average = math.Round(sum.Average*10) / 10
		out[id] = sum
	}
	return out, nil
}
