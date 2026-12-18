package command

import (
	"context"
	"fmt"
	"testing"
	"time"

	activityport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/activity/application/port"
	activitydomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/activity/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
)

// fakeTx — WithinTx просто зовёт fn(nil): фейковые репозитории ниже q не
// используют, им негде — только собирают записи в память.
type fakeTx struct{}

func (fakeTx) WithinTx(ctx context.Context, fn func(db.Querier) error) error { return fn(nil) }

type snapshot struct {
	points   int
	kyu, dan *int
}

// fakeRepo повторяет уникальный индекс (user_id, dedup_key) настоящей
// таблицы: строка с уже виденным ключом не сохраняется.
type fakeRepo struct {
	saved    []*activitydomain.Entry
	keys     map[string]bool
	snapshot map[int64]snapshot
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{snapshot: map[int64]snapshot{}, keys: map[string]bool{}}
}

func (f *fakeRepo) Save(_ context.Context, _ db.Querier, e *activitydomain.Entry) (bool, error) {
	if e.DedupKey() != "" {
		k := fmt.Sprintf("%d/%s", e.UserID(), e.DedupKey())
		if f.keys[k] {
			return false, nil
		}
		f.keys[k] = true
	}
	f.saved = append(f.saved, e)
	return true, nil
}
func (f *fakeRepo) ListByUser(context.Context, int64, int, int64) ([]*activitydomain.Entry, int, error) {
	return nil, 0, nil
}
func (f *fakeRepo) ListByUserDay(context.Context, int64, time.Time, int, int64) ([]*activitydomain.Entry, int, error) {
	return nil, 0, nil
}

func (f *fakeRepo) ListActiveDates(context.Context, int64, time.Time) ([]time.Time, error) {
	return nil, nil
}
func (f *fakeRepo) CountByDay(context.Context, int64, time.Time, time.Time) (map[string]int, error) {
	return map[string]int{}, nil
}
func (f *fakeRepo) RankSnapshot(_ context.Context, userID int64) (int, *int, *int, bool, error) {
	s, ok := f.snapshot[userID]
	if !ok {
		return 0, nil, nil, false, nil
	}
	return s.points, s.kyu, s.dan, true, nil
}
func (f *fakeRepo) SaveRankSnapshot(_ context.Context, _ db.Querier, userID int64, points int, kyu, dan *int) error {
	f.snapshot[userID] = snapshot{points: points, kyu: kyu, dan: dan}
	return nil
}

type fakeTasks struct{ task *activityport.Task }

func (f *fakeTasks) Get(context.Context, int64) (*activityport.Task, error) { return f.task, nil }

type fakeLessons struct{ lesson *activityport.Lesson }

func (f *fakeLessons) Get(context.Context, int64) (*activityport.Lesson, error) { return f.lesson, nil }

// fakeSubmissions — firsts: задача -> id первого зачтённого сабмита.
type fakeSubmissions struct {
	firsts map[int64]int64
	points int
}

func (f *fakeSubmissions) FirstPassedSubmissionIDs(_ context.Context, _ int64, taskIDs []int64) (map[int64]int64, error) {
	out := map[int64]int64{}
	for _, id := range taskIDs {
		if sub, ok := f.firsts[id]; ok {
			out[id] = sub
		}
	}
	return out, nil
}
func (f *fakeSubmissions) DojoPoints(context.Context, int64) (int, error) { return f.points, nil }

type fakeRank struct {
	kyu    int
	danMap map[int]int
}

func (f *fakeRank) Kyu(context.Context, int64) (int, error) { return f.kyu, nil }
func (f *fakeRank) Dan(rating int) (int, bool) {
	d, ok := f.danMap[rating]
	return d, ok
}

type fakeDuelRating struct{ rating int }

func (f *fakeDuelRating) Rating(context.Context, int64) (int, error) { return f.rating, nil }

func kindsOf(entries []*activitydomain.Entry) []activitydomain.Kind {
	var kinds []activitydomain.Kind
	for _, e := range entries {
		kinds = append(kinds, e.Kind())
	}
	return kinds
}

// Первое прохождение без снимка ранга: "+N" — очки самой задачи, а не вся
// карьерная сумма (раньше без снимка писалось "+<все очки>").
func TestRecordSubmissionPassedFirstPassGainIsTaskPoints(t *testing.T) {
	repo := newFakeRepo()
	s := &Service{
		repo: repo, tx: fakeTx{},
		tasks:       &fakeTasks{task: &activityport.Task{ID: 1, Title: "Два числа", Points: 5}},
		lessons:     &fakeLessons{},
		submissions: &fakeSubmissions{firsts: map[int64]int64{1: 100}, points: 120},
		rank:        &fakeRank{kyu: 7},
	}
	if err := s.RecordSubmissionPassed(context.Background(), 1, 1, 100); err != nil {
		t.Fatalf("RecordSubmissionPassed() вернул ошибку: %v", err)
	}
	if len(repo.saved) != 1 {
		t.Fatalf("ожидали 1 запись (без роста кю и без урока), получили %d: %+v", len(repo.saved), repo.saved)
	}
	e := repo.saved[0]
	if e.Kind() != activitydomain.KindSubmissionPassed || e.Gain() != "+5" {
		t.Errorf("entry = %+v, ожидали submission_passed с gain +5 (очки задачи)", e)
	}
}

func TestRecordSubmissionPassedGainIgnoresSnapshotDelta(t *testing.T) {
	repo := newFakeRepo()
	repo.snapshot[1] = snapshot{points: 10}
	s := &Service{
		repo: repo, tx: fakeTx{},
		tasks:       &fakeTasks{task: &activityport.Task{ID: 1, Title: "Задача", Points: 3}},
		lessons:     &fakeLessons{},
		submissions: &fakeSubmissions{firsts: map[int64]int64{1: 7}, points: 25},
		rank:        &fakeRank{kyu: 10},
	}
	if err := s.RecordSubmissionPassed(context.Background(), 1, 1, 7); err != nil {
		t.Fatalf("RecordSubmissionPassed() вернул ошибку: %v", err)
	}
	if repo.saved[0].Gain() != "+3" {
		t.Errorf("Gain() = %q, ожидали +3 — очки задачи, а не разница со снимком", repo.saved[0].Gain())
	}
}

// Повторное решение уже решённой задачи в ленту не пишется вовсе: ни
// "сдана задача", ни "закрыт урок", ни рост ранга.
func TestRecordSubmissionPassedResolveWritesNothing(t *testing.T) {
	repo := newFakeRepo()
	s := &Service{
		repo: repo, tx: fakeTx{},
		tasks:       &fakeTasks{task: &activityport.Task{ID: 2, Title: "Задача", LessonID: int64Ptr(9), Points: 5}},
		lessons:     &fakeLessons{lesson: &activityport.Lesson{ID: 9, Title: "Урок 1", TaskIDs: []int64{1, 2}}},
		submissions: &fakeSubmissions{firsts: map[int64]int64{1: 10, 2: 20}, points: 10},
		rank:        &fakeRank{kyu: 10},
	}
	if err := s.RecordSubmissionPassed(context.Background(), 1, 2, 35); err != nil {
		t.Fatalf("RecordSubmissionPassed() вернул ошибку: %v", err)
	}
	if len(repo.saved) != 0 {
		t.Fatalf("повторное решение не должно попадать в ленту, получили %+v", kindsOf(repo.saved))
	}
}

// Повторная доставка того же события (отметка обработки не успела
// записаться) не дублирует строки — даже когда снимок ранга откатился и
// рост кю детектится заново, строку держит ключ дедупликации.
func TestRecordSubmissionPassedRedeliveryIsNoOp(t *testing.T) {
	repo := newFakeRepo()
	kyu9 := 9
	repo.snapshot[1] = snapshot{points: 8, kyu: &kyu9}
	s := &Service{
		repo: repo, tx: fakeTx{},
		tasks:       &fakeTasks{task: &activityport.Task{ID: 2, Title: "Задача", LessonID: int64Ptr(9), Points: 2}},
		lessons:     &fakeLessons{lesson: &activityport.Lesson{ID: 9, Title: "Урок 1", TaskIDs: []int64{1, 2}}},
		submissions: &fakeSubmissions{firsts: map[int64]int64{1: 10, 2: 20}, points: 10},
		rank:        &fakeRank{kyu: 8},
	}
	for range 2 {
		if err := s.RecordSubmissionPassed(context.Background(), 1, 2, 20); err != nil {
			t.Fatalf("RecordSubmissionPassed() вернул ошибку: %v", err)
		}
	}
	repo.snapshot[1] = snapshot{points: 8, kyu: &kyu9}
	if err := s.RecordSubmissionPassed(context.Background(), 1, 2, 20); err != nil {
		t.Fatalf("RecordSubmissionPassed() вернул ошибку: %v", err)
	}
	got := kindsOf(repo.saved)
	want := []activitydomain.Kind{activitydomain.KindSubmissionPassed, activitydomain.KindLessonClosed, activitydomain.KindRankIncreased}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("строки = %v, ожидали ровно %v", got, want)
	}
}

func TestRecordSubmissionPassedClosesLessonWhenAllTasksSolved(t *testing.T) {
	repo := newFakeRepo()
	s := &Service{
		repo: repo, tx: fakeTx{},
		tasks:       &fakeTasks{task: &activityport.Task{ID: 2, Title: "Задача", LessonID: int64Ptr(9)}},
		lessons:     &fakeLessons{lesson: &activityport.Lesson{ID: 9, Title: "Урок 1", TaskIDs: []int64{1, 2}}},
		submissions: &fakeSubmissions{firsts: map[int64]int64{1: 10, 2: 20}, points: 5},
		rank:        &fakeRank{kyu: 10},
	}
	if err := s.RecordSubmissionPassed(context.Background(), 1, 2, 20); err != nil {
		t.Fatalf("RecordSubmissionPassed() вернул ошибку: %v", err)
	}
	kinds := kindsOf(repo.saved)
	if len(repo.saved) != 2 || kinds[1] != activitydomain.KindLessonClosed {
		t.Fatalf("ожидали submission_passed+lesson_closed, получили %+v", kinds)
	}
}

// Урок закрыл не этот сабмит, а более поздний первый зачёт другой задачи
// (консьюмер отстал и обрабатывает события, когда урок уже закрыт) —
// "закрыт урок" пишет только событие закрывшего сабмита.
func TestRecordSubmissionPassedLessonClosedOnlyByLastFirstPass(t *testing.T) {
	repo := newFakeRepo()
	s := &Service{
		repo: repo, tx: fakeTx{},
		tasks:       &fakeTasks{task: &activityport.Task{ID: 1, Title: "Задача", LessonID: int64Ptr(9)}},
		lessons:     &fakeLessons{lesson: &activityport.Lesson{ID: 9, Title: "Урок 1", TaskIDs: []int64{1, 2}}},
		submissions: &fakeSubmissions{firsts: map[int64]int64{1: 10, 2: 20}, points: 5},
		rank:        &fakeRank{kyu: 10},
	}
	if err := s.RecordSubmissionPassed(context.Background(), 1, 1, 10); err != nil {
		t.Fatalf("RecordSubmissionPassed() вернул ошибку: %v", err)
	}
	if len(repo.saved) != 1 {
		t.Fatalf("урок закрыл сабмит 20, а не 10 — ожидали только submission_passed, получили %+v", kindsOf(repo.saved))
	}
}

func TestRecordSubmissionPassedDoesNotCloseLessonWhenTasksRemain(t *testing.T) {
	repo := newFakeRepo()
	s := &Service{
		repo: repo, tx: fakeTx{},
		tasks:       &fakeTasks{task: &activityport.Task{ID: 2, Title: "Задача", LessonID: int64Ptr(9)}},
		lessons:     &fakeLessons{lesson: &activityport.Lesson{ID: 9, Title: "Урок 1", TaskIDs: []int64{1, 2, 3}}},
		submissions: &fakeSubmissions{firsts: map[int64]int64{1: 10, 2: 20}, points: 5},
		rank:        &fakeRank{kyu: 10},
	}
	if err := s.RecordSubmissionPassed(context.Background(), 1, 2, 20); err != nil {
		t.Fatalf("RecordSubmissionPassed() вернул ошибку: %v", err)
	}
	if len(repo.saved) != 1 {
		t.Fatalf("урок с недосданными задачами не должен закрываться, получили %+v", repo.saved)
	}
}

func TestRecordSubmissionPassedDetectsKyuIncrease(t *testing.T) {
	repo := newFakeRepo()
	kyu9 := 9
	repo.snapshot[1] = snapshot{points: 8, kyu: &kyu9}
	s := &Service{
		repo: repo, tx: fakeTx{},
		tasks:       &fakeTasks{task: &activityport.Task{ID: 1, Title: "Задача"}},
		lessons:     &fakeLessons{},
		submissions: &fakeSubmissions{firsts: map[int64]int64{1: 1}, points: 10},
		rank:        &fakeRank{kyu: 8}, // 8 < 9 — рост (кю считает от 10 к 1)
	}
	if err := s.RecordSubmissionPassed(context.Background(), 1, 1, 1); err != nil {
		t.Fatalf("RecordSubmissionPassed() вернул ошибку: %v", err)
	}
	kinds := kindsOf(repo.saved)
	if len(repo.saved) != 2 || kinds[1] != activitydomain.KindRankIncreased {
		t.Fatalf("ожидали submission_passed+rank_increased, получили %+v", kinds)
	}
}

func TestRecordSubmissionPassedNoRankIncreaseWhenKyuUnchanged(t *testing.T) {
	repo := newFakeRepo()
	kyu8 := 8
	repo.snapshot[1] = snapshot{points: 8, kyu: &kyu8}
	s := &Service{
		repo: repo, tx: fakeTx{},
		tasks:       &fakeTasks{task: &activityport.Task{ID: 1, Title: "Задача"}},
		lessons:     &fakeLessons{},
		submissions: &fakeSubmissions{firsts: map[int64]int64{1: 1}, points: 9},
		rank:        &fakeRank{kyu: 8},
	}
	if err := s.RecordSubmissionPassed(context.Background(), 1, 1, 1); err != nil {
		t.Fatalf("RecordSubmissionPassed() вернул ошибку: %v", err)
	}
	if len(repo.saved) != 1 {
		t.Fatalf("кю не изменился — rank_increased быть не должно, получили %+v", repo.saved)
	}
}

func TestRecordDuelFinishedWinnerAndLoserTitles(t *testing.T) {
	repo := newFakeRepo()
	winnerID := int64(1)
	delta := 14
	s := &Service{
		repo: repo, tx: fakeTx{},
		rank:       &fakeRank{danMap: map[int]int{}},
		duelRating: &fakeDuelRating{rating: 1014},
	}
	if err := s.RecordDuelFinished(context.Background(), 77, 1, 2, &winnerID, true, &delta); err != nil {
		t.Fatalf("RecordDuelFinished() вернул ошибку: %v", err)
	}
	if len(repo.saved) != 2 {
		t.Fatalf("ожидали по одной записи на участника, получили %d", len(repo.saved))
	}
	winner, loser := repo.saved[0], repo.saved[1]
	if winner.Title() != "дуэль сыграна — победа" || winner.Gain() != "+14 Эло" {
		t.Errorf("winner entry = %+v", winner)
	}
	if loser.Title() != "дуэль сыграна — поражение" || loser.Gain() != "−14 Эло" {
		t.Errorf("loser entry = %+v", loser)
	}
}

// Повторная доставка duels.Finished — строки "дуэль сыграна" не дублируются.
func TestRecordDuelFinishedRedeliveryIsNoOp(t *testing.T) {
	repo := newFakeRepo()
	winnerID := int64(1)
	delta := 14
	s := &Service{repo: repo, tx: fakeTx{}, rank: &fakeRank{danMap: map[int]int{}}, duelRating: &fakeDuelRating{rating: 1014}}
	for range 2 {
		if err := s.RecordDuelFinished(context.Background(), 77, 1, 2, &winnerID, true, &delta); err != nil {
			t.Fatalf("RecordDuelFinished() вернул ошибку: %v", err)
		}
	}
	if len(repo.saved) != 2 {
		t.Fatalf("ожидали по одной строке на участника, получили %d", len(repo.saved))
	}
}

func TestRecordDuelFinishedDraw(t *testing.T) {
	repo := newFakeRepo()
	s := &Service{repo: repo, tx: fakeTx{}, rank: &fakeRank{}, duelRating: &fakeDuelRating{}}
	if err := s.RecordDuelFinished(context.Background(), 5, 1, 2, nil, true, nil); err != nil {
		t.Fatalf("RecordDuelFinished() вернул ошибку: %v", err)
	}
	for _, e := range repo.saved {
		if e.Title() != "дуэль сыграна — ничья" || e.Gain() != "" {
			t.Errorf("draw entry = %+v", e)
		}
	}
}

func TestRecordDuelFinishedDetectsDanIncrease(t *testing.T) {
	repo := newFakeRepo()
	winnerID := int64(1)
	delta := 20
	s := &Service{
		repo: repo, tx: fakeTx{},
		rank:       &fakeRank{danMap: map[int]int{1200: 2}},
		duelRating: &fakeDuelRating{rating: 1200},
	}
	if err := s.RecordDuelFinished(context.Background(), 6, 1, 2, &winnerID, true, &delta); err != nil {
		t.Fatalf("RecordDuelFinished() вернул ошибку: %v", err)
	}
	var winnerKinds []activitydomain.Kind
	for _, e := range repo.saved {
		if e.UserID() == 1 {
			winnerKinds = append(winnerKinds, e.Kind())
		}
	}
	if len(winnerKinds) != 2 || winnerKinds[1] != activitydomain.KindRankIncreased {
		t.Fatalf("ожидали у победителя duel_played+rank_increased, получили %+v", winnerKinds)
	}
}

func int64Ptr(v int64) *int64 { return &v }
