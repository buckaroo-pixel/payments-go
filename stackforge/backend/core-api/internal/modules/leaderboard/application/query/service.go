// Package query — единственная читающая операция leaderboard: Top,
// составляет read-модель Entry из проекции в Redis + обогащения через
// UserReader.
package query

import (
	"context"
	"strconv"

	leaderboardport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/leaderboard/application/port"
)

type Service struct {
	repo    leaderboardport.Repository
	courses leaderboardport.CourseReader
	users   leaderboardport.UserReader
}

func NewService(repo leaderboardport.Repository, coursesReader leaderboardport.CourseReader, usersReader leaderboardport.UserReader) *Service {
	return &Service{repo: repo, courses: coursesReader, users: usersReader}
}

// Entry — строка лидерборда. Это read-модель (проекция), а не агрегат:
// собственных инвариантов у неё нет.
type Entry struct {
	Rank     int   `json:"rank"`
	UserID   int64 `json:"user_id"`
	Progress int   `json:"progress"`
	// Ник, а не email: лидерборд курса видят все его студенты, чужие адреса
	// в нём светиться не должны.
	Nickname    string `json:"nickname"`
	DisplayName string `json:"display_name"`
}

func (s *Service) Top(ctx context.Context, courseID int64, limit int) ([]Entry, error) {
	if _, err := s.courses.Get(ctx, courseID); err != nil {
		return nil, err
	}

	rows, err := s.repo.Top(ctx, courseID, int64(limit))
	if err != nil {
		return nil, err
	}

	entries := make([]Entry, len(rows))
	for i, z := range rows {
		userID, _ := strconv.ParseInt(z.Member.(string), 10, 64)
		e := Entry{Rank: i + 1, UserID: userID, Progress: int(z.Score)}

		u, err := s.users.GetByID(ctx, userID)
		if err != nil {
			return nil, err
		}
		if u != nil {
			e.Nickname = u.Nickname
			e.DisplayName = u.DisplayName
		}
		entries[i] = e
	}
	return entries, nil
}
