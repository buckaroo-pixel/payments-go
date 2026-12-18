package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/auth"
	usersdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/users/domain"
)

type fakeRoleChanger struct {
	actor, target int64
	role          string
}

func (f *fakeRoleChanger) ChangeRole(_ context.Context, actorID, targetID int64, role string) (*usersdomain.User, error) {
	f.actor, f.target, f.role = actorID, targetID, role
	u := usersdomain.Hydrate(targetID, "t@x.test", "", false, usersdomain.RoleStudent, "t", "", "", "", time.Now(), time.Now())
	if err := u.ChangeRole(role, actorID); err != nil {
		return nil, err
	}
	return u, nil
}

func roleRouter(t *testing.T, cmd RoleChanger) (http.Handler, *auth.Service) {
	t.Helper()
	authSvc := auth.NewService("test-secret", nil)
	r := chi.NewRouter()
	r.Use(authSvc.Middleware)
	RegisterAdminRoleRoutes(r, cmd)
	return r, authSvc
}

func doPatch(t *testing.T, h http.Handler, authSvc *auth.Service, role, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	token, _, err := authSvc.IssueAccessToken(1, "a@x.test", true, role)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPatch, path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestChangeRoleRequiresAdmin(t *testing.T) {
	cmd := &fakeRoleChanger{}
	h, authSvc := roleRouter(t, cmd)
	for _, role := range []string{usersdomain.RoleStudent, usersdomain.RoleTeacher} {
		rec := doPatch(t, h, authSvc, role, "/admin/users/2/role", `{"role":"admin"}`)
		if rec.Code != http.StatusForbidden {
			t.Errorf("%s: код %d, ожидали 403", role, rec.Code)
		}
	}
	if cmd.target != 0 {
		t.Fatal("команда не должна вызываться без роли admin")
	}
}

func TestChangeRoleByAdmin(t *testing.T) {
	cmd := &fakeRoleChanger{}
	h, authSvc := roleRouter(t, cmd)

	rec := doPatch(t, h, authSvc, usersdomain.RoleAdmin, "/admin/users/2/role", `{"role":"teacher"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("код %d, тело %s", rec.Code, rec.Body)
	}
	if cmd.actor != 1 || cmd.target != 2 || cmd.role != usersdomain.RoleTeacher {
		t.Fatalf("вызов команды: %+v", cmd)
	}
	if !strings.Contains(rec.Body.String(), `"role":"teacher"`) {
		t.Fatalf("в ответе нет новой роли: %s", rec.Body)
	}

	if rec := doPatch(t, h, authSvc, usersdomain.RoleAdmin, "/admin/users/2/role", `{"role":"root"}`); rec.Code != http.StatusBadRequest {
		t.Errorf("неизвестная роль: код %d, ожидали 400", rec.Code)
	}
	if rec := doPatch(t, h, authSvc, usersdomain.RoleAdmin, "/admin/users/abc/role", `{"role":"teacher"}`); rec.Code != http.StatusBadRequest {
		t.Errorf("кривой id: код %d, ожидали 400", rec.Code)
	}
}
