package query

import (
	"context"
	"testing"

	usersport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/users/application/port"
	usersdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/users/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
)

// searchRepo — реализует только Search; остальные методы порта Search не
// вызывает (встроенный nil-интерфейс уронит тест, если это изменится).
type searchRepo struct {
	usersport.Repository
	result    []*usersdomain.User
	gotQ      string
	gotRole   string
	gotLimit  int
	callCount int
}

func (f *searchRepo) Search(_ context.Context, q, role string, limit int) ([]*usersdomain.User, error) {
	f.callCount++
	f.gotQ, f.gotRole, f.gotLimit = q, role, limit
	return f.result, nil
}

func TestSearchRejectsUnknownRole(t *testing.T) {
	repo := &searchRepo{}
	_, err := NewService(repo).Search(context.Background(), "ann", "superuser")
	if e, ok := apperr.As(err); !ok || e.Kind != apperr.KindInvalid {
		t.Fatalf("Search() с неизвестной ролью = %v, ожидали apperr.Invalid", err)
	}
	if repo.callCount != 0 {
		t.Fatal("неизвестная роль не должна доходить до репозитория")
	}
}

func TestSearchTrimsQueryAndCapsLimit(t *testing.T) {
	repo := &searchRepo{}
	list, err := NewService(repo).Search(context.Background(), "  ann  ", usersdomain.RoleTeacher)
	if err != nil {
		t.Fatal(err)
	}
	if repo.gotQ != "ann" || repo.gotRole != usersdomain.RoleTeacher || repo.gotLimit != SearchLimit {
		t.Fatalf("в репозиторий ушло q=%q role=%q limit=%d", repo.gotQ, repo.gotRole, repo.gotLimit)
	}
	// nil из репозитория — пустой срез наружу (в JSON [] , не null).
	if list == nil || len(list) != 0 {
		t.Fatalf("ожидали пустой не-nil срез, получили %v", list)
	}
}
