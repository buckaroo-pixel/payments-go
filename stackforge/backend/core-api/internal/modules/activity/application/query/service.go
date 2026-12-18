// Package query — операции activity, которые только читают: лента, серия
// дней подряд, активность за последние N дней (полоска практики).
package query

import (
	"context"
	"time"

	activityport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/activity/application/port"
	activitydomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/activity/domain"
)

// PracticeDays — сколько последних дней показывает полоска практики (см.
// Волна 2, Блок 5, "14 дней, пропуски серым").
const PracticeDays = 14

type Service struct {
	repo activityport.Repository
}

func NewService(repo activityport.Repository) *Service {
	return &Service{repo: repo}
}

// ListMine — лента, свежее сверху.
func (s *Service) ListMine(ctx context.Context, userID int64, limit int, cursor int64) ([]*activitydomain.Entry, int, error) {
	return s.repo.ListByUser(ctx, userID, limit, cursor)
}

// ListDay — события одного календарного дня UTC, свежее сверху.
func (s *Service) ListDay(ctx context.Context, userID int64, day time.Time, limit int, cursor int64) ([]*activitydomain.Entry, int, error) {
	return s.repo.ListByUserDay(ctx, userID, day, limit, cursor)
}

// Calendar — календарь активности профиля за выбранный календарный год.
func (s *Service) Calendar(ctx context.Context, userID int64, year int) (activitydomain.Calendar, error) {
	now := time.Now().UTC()
	from, until := activitydomain.YearRange(year)
	counts, err := s.repo.CountByDay(ctx, userID, from, until)
	if err != nil {
		return activitydomain.Calendar{}, err
	}
	cal := activitydomain.BuildYearCalendar(counts, year, now)
	if year == now.Year() {
		cal.CurrentStreak, err = s.Streak(ctx, userID)
		if err != nil {
			return activitydomain.Calendar{}, err
		}
	}
	return cal, nil
}

// Streak — сколько дней подряд по сегодня (или по вчера, если сегодня ещё
// ничего не было — серия не обнуляется до конца дня) у пользователя есть
// хоть одно событие любого из четырёх видов. 0 — серии нет.
func (s *Service) Streak(ctx context.Context, userID int64) (int, error) {
	// С запасом на год назад — реальная серия почти всегда короче, но не
	// диктуем календарным окном то, что должно определяться только
	// непрерывностью дней.
	dates, err := s.repo.ListActiveDates(ctx, userID, time.Now().AddDate(-1, 0, 0))
	if err != nil {
		return 0, err
	}
	active := make(map[string]bool, len(dates))
	for _, d := range dates {
		active[d.Format("2006-01-02")] = true
	}

	today := time.Now()
	if !active[today.Format("2006-01-02")] {
		today = today.AddDate(0, 0, -1)
		if !active[today.Format("2006-01-02")] {
			return 0, nil
		}
	}
	streak := 0
	for d := today; active[d.Format("2006-01-02")]; d = d.AddDate(0, 0, -1) {
		streak++
	}
	return streak, nil
}

// PracticeStrip — последние PracticeDays дней (старые слева, сегодня
// справа) с флагом "было событие" на каждый — источник полоски практики.
func (s *Service) PracticeStrip(ctx context.Context, userID int64) ([]bool, error) {
	since := time.Now().AddDate(0, 0, -(PracticeDays - 1))
	dates, err := s.repo.ListActiveDates(ctx, userID, since)
	if err != nil {
		return nil, err
	}
	active := make(map[string]bool, len(dates))
	for _, d := range dates {
		active[d.Format("2006-01-02")] = true
	}
	strip := make([]bool, PracticeDays)
	for i := range strip {
		day := since.AddDate(0, 0, i)
		strip[i] = active[day.Format("2006-01-02")]
	}
	return strip, nil
}
