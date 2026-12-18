package http

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	usersport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/users/application/port"
	usersquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/users/application/query"
	usersdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/users/domain"
)

type searchRepo struct {
	usersport.Repository
	result []*usersdomain.User
}

func (f *searchRepo) Search(context.Context, string, string, int) ([]*usersdomain.User, error) {
	return f.result, nil
}

func (f *searchRepo) SearchByNickname(context.Context, string, string, int) ([]*usersdomain.User, error) {
	return f.result, nil
}

func passThrough(next http.Handler) http.Handler { return next }

func serve(t *testing.T, repo *searchRepo, target string) *httptest.ResponseRecorder {
	t.Helper()
	r := chi.NewRouter()
	RegisterAdminRoutes(r, usersquery.NewService(repo), passThrough)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
	return rec
}

func servePublic(t *testing.T, repo *searchRepo, target string) *httptest.ResponseRecorder {
	t.Helper()
	r := chi.NewRouter()
	RegisterPublicSearchRoutes(r, usersquery.NewService(repo))
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
	return rec
}

// Пустой результат — {"items":[]}, не null: фронт зовёт .map без проверки.
func TestAdminUsersEmptyIsArray(t *testing.T) {
	rec := serve(t, &searchRepo{}, "/admin/users?q=nobody")
	if rec.Code != http.StatusOK {
		t.Fatalf("код %d, тело %s", rec.Code, rec.Body)
	}
	var body map[string]json.RawMessage
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if string(body["items"]) != "[]" {
		t.Fatalf("items = %s, ожидали []", body["items"])
	}
}

func TestAdminUsersItemShape(t *testing.T) {
	u := usersdomain.Hydrate(7, "ann@x.test", "hash", true, usersdomain.RoleTeacher, "ann", "Анна", "Иванова", "", time.Now(), time.Now())
	rec := serve(t, &searchRepo{result: []*usersdomain.User{u}}, "/admin/users?q=ann&role=teacher")
	if rec.Code != http.StatusOK {
		t.Fatalf("код %d, тело %s", rec.Code, rec.Body)
	}
	var body struct {
		Items []map[string]any `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if len(body.Items) != 1 {
		t.Fatalf("items = %v", body.Items)
	}
	item := body.Items[0]
	if item["id"] != float64(7) || item["email"] != "ann@x.test" || item["nickname"] != "ann" ||
		item["display_name"] != "Анна Иванова" || item["role"] != "teacher" {
		t.Fatalf("неожиданная строка %v", item)
	}
	if _, leaked := item["password_hash"]; leaked {
		t.Fatal("хеш пароля не должен попадать в ответ")
	}
}

func TestAdminUsersUnknownRoleIs400(t *testing.T) {
	rec := serve(t, &searchRepo{}, "/admin/users?role=root")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("код %d, ожидали 400", rec.Code)
	}
}

func TestPublicUsersSearchDoesNotLeakPrivateFields(t *testing.T) {
	u := usersdomain.Hydrate(7, "ann@x.test", "hash", true, usersdomain.RoleTeacher, "ann", "Анна", "Иванова", "", time.Now(), time.Now())
	rec := servePublic(t, &searchRepo{result: []*usersdomain.User{u}}, "/users/search?q=ann")
	if rec.Code != http.StatusOK {
		t.Fatalf("код %d, тело %s", rec.Code, rec.Body)
	}
	var body struct {
		Items []map[string]any `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if len(body.Items) != 1 || body.Items[0]["nickname"] != "ann" || body.Items[0]["display_name"] != "Анна Иванова" {
		t.Fatalf("неожиданная строка %v", body.Items)
	}
	if _, leaked := body.Items[0]["email"]; leaked {
		t.Fatal("публичный поиск не должен отдавать email")
	}
	if _, leaked := body.Items[0]["role"]; leaked {
		t.Fatal("публичный поиск не должен отдавать роль")
	}
}
