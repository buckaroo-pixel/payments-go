package command

import (
	"context"
	"testing"
	"time"

	crport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/courserequests/application/port"
	crdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/courserequests/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
)

type fakeTx struct{}

func (fakeTx) WithinTx(_ context.Context, fn func(db.Querier) error) error { return fn(nil) }

type fakeRepo struct{ saved []*crdomain.CourseRequest }

func (f *fakeRepo) Save(_ context.Context, _ db.Querier, r *crdomain.CourseRequest) error {
	f.saved = append(f.saved, r)
	return nil
}
func (f *fakeRepo) FindByID(context.Context, int64) (*crdomain.CourseRequest, error) { return nil, nil }
func (f *fakeRepo) List(context.Context, crdomain.State, int64, int, int64) ([]*crdomain.CourseRequest, int, error) {
	return nil, 0, nil
}
func (f *fakeRepo) FindDuplicate(context.Context, db.Querier, *crdomain.CourseRequest, time.Time) (*crdomain.CourseRequest, error) {
	return nil, nil
}

type fakeGroups struct{}

func (fakeGroups) Get(context.Context, int64) (*crport.Group, error) {
	return &crport.Group{ID: 1, CourseID: 7, OwnerID: 5}, nil
}

func TestCreateRequiresOwnerOrAdmin(t *testing.T) {
	repo := &fakeRepo{}
	s := NewService(repo, fakeTx{}, fakeGroups{})
	_, err := s.Create(context.Background(), 6, false, 1, "поправить")
	if e, ok := apperr.As(err); !ok || e.Kind != apperr.KindForbidden {
		t.Fatalf("чужой поток: %v", err)
	}
	r, err := s.Create(context.Background(), 5, false, 1, "поправить")
	if err != nil || r.CourseID() != 7 {
		t.Fatalf("владелец: %v; курс должен браться из потока", err)
	}
	if _, err := s.Create(context.Background(), 99, true, 1, "админ"); err != nil {
		t.Fatalf("admin: %v", err)
	}
	if len(repo.saved) != 2 {
		t.Fatalf("сохранено %d", len(repo.saved))
	}
}
