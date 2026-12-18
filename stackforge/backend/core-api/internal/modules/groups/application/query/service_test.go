package query

import (
	"context"
	"testing"
	"time"

	groupsport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/groups/application/port"
)

type fakeUsers struct {
	lastSeen map[int64]*time.Time
}

func (f *fakeUsers) GetByID(context.Context, int64) (*groupsport.User, error) { return nil, nil }
func (f *fakeUsers) GetMany(context.Context, []int64) ([]groupsport.User, error) {
	return nil, nil
}
func (f *fakeUsers) LastSeenAt(_ context.Context, id int64) (*time.Time, error) {
	return f.lastSeen[id], nil
}

func (f *fakeUsers) LastSeenAtBatch(context.Context, []int64) (map[int64]time.Time, error) {
	return nil, nil
}

type fakeSubmissions struct {
	stuck map[int64]*groupsport.StuckTest
}

func (f *fakeSubmissions) SolvedCount(context.Context, int64, []int64) (int, error) { return 0, nil }
func (f *fakeSubmissions) StuckOn(_ context.Context, userID, _ int64) (*groupsport.StuckTest, error) {
	return f.stuck[userID], nil
}
func (f *fakeSubmissions) StuckPairs(context.Context, []int64, []int64) (map[int64][]int64, error) {
	return nil, nil
}
func (f *fakeSubmissions) ListPendingReview(context.Context, []int64, []int64, int, int64) ([]groupsport.PendingSubmission, int, error) {
	return nil, 0, nil
}
func (f *fakeSubmissions) ProgressCells(context.Context, []int64, []int64) ([]groupsport.ProgressCell, error) {
	return nil, nil
}
func (f *fakeSubmissions) CountPendingReview(context.Context, []int64, []int64) (int, error) {
	return 0, nil
}

func TestAttentionFor(t *testing.T) {
	longAgo := time.Now().Add(-10 * 24 * time.Hour)
	recently := time.Now().Add(-2 * 24 * time.Hour)

	t.Run("неактивность больше недели — внимание", func(t *testing.T) {
		s := &Service{users: &fakeUsers{lastSeen: map[int64]*time.Time{1: &longAgo}}, submissions: &fakeSubmissions{}}
		got := s.attentionFor(context.Background(), 1, 40, nil)
		if got == nil || got.Kind != "inactive" {
			t.Fatalf("ожидали inactive, получили %+v", got)
		}
	})

	t.Run("неактивность меньше недели — без внимания", func(t *testing.T) {
		s := &Service{users: &fakeUsers{lastSeen: map[int64]*time.Time{1: &recently}}, submissions: &fakeSubmissions{}}
		got := s.attentionFor(context.Background(), 1, 40, nil)
		if got != nil {
			t.Fatalf("ожидали nil, получили %+v", got)
		}
	})

	t.Run("курс пройден на 100% — неактивность не считается", func(t *testing.T) {
		s := &Service{users: &fakeUsers{lastSeen: map[int64]*time.Time{1: &longAgo}}, submissions: &fakeSubmissions{}}
		got := s.attentionFor(context.Background(), 1, 100, nil)
		if got != nil {
			t.Fatalf("ожидали nil при 100%% прогресса, получили %+v", got)
		}
	})

	t.Run("застревание на тесте перебивает неактивность", func(t *testing.T) {
		s := &Service{
			users:       &fakeUsers{lastSeen: map[int64]*time.Time{1: &recently}},
			submissions: &fakeSubmissions{stuck: map[int64]*groupsport.StuckTest{1: {Name: "права каталога", Attempts: 6}}},
		}
		got := s.attentionFor(context.Background(), 1, 40, []int64{101})
		if got == nil || got.Kind != "stuck_test" || got.TestName != "права каталога" || got.TaskID != 101 {
			t.Fatalf("ожидали stuck_test по задаче 101, получили %+v", got)
		}
	})
}

func TestSortRosterByNeed(t *testing.T) {
	roster := []RosterEntry{
		{UserID: 1, ProgressPct: 90},                                            // без внимания, далеко продвинулся
		{UserID: 2, ProgressPct: 40, Attention: &Attention{Kind: "inactive"}},   // неактивен
		{UserID: 3, ProgressPct: 60},                                            // без внимания, меньше прогресс
		{UserID: 4, ProgressPct: 50, Attention: &Attention{Kind: "stuck_test"}}, // застрял на тесте
	}
	sortRosterByNeed(roster)

	got := make([]int64, len(roster))
	for i, e := range roster {
		got[i] = e.UserID
	}
	want := []int64{4, 2, 3, 1} // stuck_test, inactive, затем без внимания по возрастанию прогресса
	if len(got) != len(want) {
		t.Fatalf("длина не совпадает: %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("порядок %v, ожидали %v", got, want)
		}
	}
}
