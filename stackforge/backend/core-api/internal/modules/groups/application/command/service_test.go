package command

import (
	"context"
	"testing"
	"time"

	groupsport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/groups/application/port"
	groupsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/groups/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
)

type fakeTx struct{}

func (fakeTx) WithinTx(ctx context.Context, fn func(db.Querier) error) error { return fn(nil) }

// fakeRepo — реализует только то, что реально нужно тестам SendNote;
// остальные методы groupsport.Repository — заглушки нулевого поведения,
// интерфейс требует их все, но SendNote их не вызывает.
type fakeRepo struct {
	group        *groupsdomain.Group
	isMember     bool
	hasNoteToday bool
	saved        []*groupsdomain.TeacherNote
	saveErr      error
}

func (f *fakeRepo) Save(context.Context, db.Querier, *groupsdomain.Group) error { return nil }
func (f *fakeRepo) FindRecentDuplicate(context.Context, db.Querier, *groupsdomain.Group, time.Time) (*groupsdomain.Group, error) {
	return nil, nil
}
func (f *fakeRepo) FindByID(context.Context, int64) (*groupsdomain.Group, error) {
	return f.group, nil
}
func (f *fakeRepo) Delete(context.Context, int64) (bool, error) { return false, nil }
func (f *fakeRepo) ListByOwner(context.Context, int64) ([]*groupsdomain.Group, error) {
	return nil, nil
}
func (f *fakeRepo) ListAll(context.Context, string) ([]*groupsdomain.Group, error) { return nil, nil }
func (f *fakeRepo) ListByOwnerPage(context.Context, int64, groupsport.ListFilter, int, int64) ([]*groupsdomain.Group, int, error) {
	return nil, 0, nil
}
func (f *fakeRepo) ListAllPage(context.Context, groupsport.ListFilter, int, int64) ([]*groupsdomain.Group, int, error) {
	return nil, 0, nil
}
func (f *fakeRepo) AddMember(context.Context, int64, int64) error            { return nil }
func (f *fakeRepo) RemoveMember(context.Context, int64, int64) (bool, error) { return false, nil }
func (f *fakeRepo) ListMemberIDs(context.Context, int64) ([]int64, error)    { return nil, nil }
func (f *fakeRepo) ListPeerUserIDs(context.Context, int64) ([]int64, error)  { return nil, nil }
func (f *fakeRepo) ListSchedule(context.Context, int64) ([]groupsdomain.ScheduleEntry, error) {
	return nil, nil
}
func (f *fakeRepo) ReplaceSchedule(context.Context, db.Querier, int64, []groupsdomain.ScheduleEntry) error {
	return nil
}
func (f *fakeRepo) ListScheduleForUser(context.Context, int64, int64) ([]groupsdomain.ScheduleEntry, error) {
	return nil, nil
}
func (f *fakeRepo) ListAllNewestPage(context.Context, int, int64) ([]*groupsdomain.Group, int, error) {
	return nil, 0, nil
}
func (f *fakeRepo) CountInstitutions(context.Context) (int, error) { return 0, nil }
func (f *fakeRepo) ListMemberIDsByGroups(context.Context, []int64) (map[int64][]int64, error) {
	return nil, nil
}

func (f *fakeRepo) IsMember(context.Context, int64, int64) (bool, error) { return f.isMember, nil }
func (f *fakeRepo) HasNoteToday(context.Context, int64, int64) (bool, error) {
	return f.hasNoteToday, nil
}
func (f *fakeRepo) SaveTeacherNote(_ context.Context, _ db.Querier, n *groupsdomain.TeacherNote) error {
	if f.saveErr != nil {
		return f.saveErr
	}
	n.MarkPersisted(int64(len(f.saved)+1), time.Now())
	f.saved = append(f.saved, n)
	return nil
}
func (f *fakeRepo) DeleteTeacherNote(_ context.Context, id int64) error {
	kept := f.saved[:0]
	for _, n := range f.saved {
		if n.ID() != id {
			kept = append(kept, n)
		}
	}
	f.saved = kept
	return nil
}

type fakeNotifier struct {
	sent []int64
	err  error
}

func (f *fakeNotifier) Notify(_ context.Context, userID int64, _, _, _ string, _ *string, _ string) error {
	if f.err != nil {
		return f.err
	}
	f.sent = append(f.sent, userID)
	return nil
}

func newGroup(ownerID int64) *groupsdomain.Group {
	g, err := groupsdomain.NewGroup("Поток", "ВУЗ", "2026", 1, ownerID)
	if err != nil {
		panic(err)
	}
	g.MarkPersisted(1, time.Now())
	return g
}

func hasKind(err error, kind apperr.Kind) bool {
	e, ok := apperr.As(err)
	return ok && e.Kind == kind
}

func TestSendNoteRejectsNonOwnerNonAdmin(t *testing.T) {
	repo := &fakeRepo{group: newGroup(1), isMember: true}
	notifier := &fakeNotifier{}
	s := NewService(repo, fakeTx{}, nil, nil, notifier, nil, nil)

	err := s.SendNote(context.Background(), 2 /* не владелец */, false, 1, 5, "привет")
	if !hasKind(err, apperr.KindForbidden) {
		t.Fatalf("SendNote() = %v, ожидали apperr.Forbidden", err)
	}
	if len(notifier.sent) != 0 || len(repo.saved) != 0 {
		t.Fatalf("не владелец не должен ни отправить уведомление, ни сохранить заметку")
	}
}

func TestSendNoteRejectsNonMember(t *testing.T) {
	repo := &fakeRepo{group: newGroup(1), isMember: false}
	notifier := &fakeNotifier{}
	s := NewService(repo, fakeTx{}, nil, nil, notifier, nil, nil)

	err := s.SendNote(context.Background(), 1, false, 1, 5, "привет")
	if !hasKind(err, apperr.KindNotFound) {
		t.Fatalf("SendNote() = %v, ожидали apperr.NotFound (студент не в потоке)", err)
	}
}

func TestSendNoteRejectsSecondNoteSameDay(t *testing.T) {
	repo := &fakeRepo{group: newGroup(1), isMember: true, hasNoteToday: true}
	notifier := &fakeNotifier{}
	s := NewService(repo, fakeTx{}, nil, nil, notifier, nil, nil)

	err := s.SendNote(context.Background(), 1, false, 1, 5, "привет")
	if !hasKind(err, apperr.KindInvalid) {
		t.Fatalf("SendNote() = %v, ожидали apperr.Invalid (дневной лимит)", err)
	}
	if len(notifier.sent) != 0 {
		t.Fatalf("дневной лимит должен остановить до отправки уведомления")
	}
}

func TestSendNoteRejectsTooLongText(t *testing.T) {
	repo := &fakeRepo{group: newGroup(1), isMember: true}
	notifier := &fakeNotifier{}
	s := NewService(repo, fakeTx{}, nil, nil, notifier, nil, nil)

	long := make([]byte, 201)
	for i := range long {
		long[i] = 'a'
	}
	err := s.SendNote(context.Background(), 1, false, 1, 5, string(long))
	if !hasKind(err, apperr.KindInvalid) {
		t.Fatalf("SendNote() = %v, ожидали apperr.Invalid (длина)", err)
	}
	if len(notifier.sent) != 0 {
		t.Fatalf("невалидный текст не должен доходить до отправки уведомления")
	}
}

func TestSendNoteOwnerSucceeds(t *testing.T) {
	repo := &fakeRepo{group: newGroup(1), isMember: true}
	notifier := &fakeNotifier{}
	s := NewService(repo, fakeTx{}, nil, nil, notifier, nil, nil)

	if err := s.SendNote(context.Background(), 1, false, 1, 5, "  не забудь про дедлайн  "); err != nil {
		t.Fatalf("SendNote() вернул ошибку: %v", err)
	}
	if len(notifier.sent) != 1 || notifier.sent[0] != 5 {
		t.Fatalf("уведомление студенту не отправлено: %+v", notifier.sent)
	}
	if len(repo.saved) != 1 || repo.saved[0].Body() != "не забудь про дедлайн" {
		t.Fatalf("заметка не сохранена или текст не обрезан: %+v", repo.saved)
	}
}

func TestSendNoteAdminSucceedsForForeignGroup(t *testing.T) {
	repo := &fakeRepo{group: newGroup(1 /* чужой владелец */), isMember: true}
	notifier := &fakeNotifier{}
	s := NewService(repo, fakeTx{}, nil, nil, notifier, nil, nil)

	if err := s.SendNote(context.Background(), 99 /* admin, не владелец */, true, 1, 5, "заметка"); err != nil {
		t.Fatalf("SendNote() вернул ошибку для admin: %v", err)
	}
	if len(repo.saved) != 1 {
		t.Fatalf("admin должен иметь право отправить заметку в чужом потоке")
	}
}

func TestSendNoteDoesNotSaveWhenNotifyFails(t *testing.T) {
	repo := &fakeRepo{group: newGroup(1), isMember: true}
	notifier := &fakeNotifier{err: apperr.Invalid("доставка недоступна")}
	s := NewService(repo, fakeTx{}, nil, nil, notifier, nil, nil)

	if err := s.SendNote(context.Background(), 1, false, 1, 5, "заметка"); err == nil {
		t.Fatal("SendNote() должен вернуть ошибку, когда уведомление не доставлено")
	}
	if len(repo.saved) != 0 {
		t.Fatalf("неудачная доставка не должна тратить дневной лимит — заметка не должна сохраняться, получили %+v", repo.saved)
	}
}

// Одновременная вторая отправка (двойной клик) прошла проверку дня, но
// упёрлась в уникальный индекс — уведомление студенту не уходит вовсе.
func TestSendNoteRaceLoserDoesNotNotify(t *testing.T) {
	repo := &fakeRepo{group: newGroup(1), isMember: true, saveErr: groupsport.ErrNoteAlreadySentToday}
	notifier := &fakeNotifier{}
	s := NewService(repo, fakeTx{}, nil, nil, notifier, nil, nil)

	err := s.SendNote(context.Background(), 1, false, 1, 5, "заметка")
	if !hasKind(err, apperr.KindInvalid) {
		t.Fatalf("SendNote() = %v, ожидали apperr.Invalid (дневной лимит)", err)
	}
	if len(notifier.sent) != 0 {
		t.Fatalf("проигравшая гонку отправка не должна слать уведомление: %+v", notifier.sent)
	}
}
