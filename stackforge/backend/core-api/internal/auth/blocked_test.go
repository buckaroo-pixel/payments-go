package auth

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// Заблокированному Middleware отвечает 403 на ещё живой access-токен;
// после разблокировки токен снова принимается.
func TestMiddlewareBlockedUser(t *testing.T) {
	s, _ := miniredisService(t)
	ctx := t.Context()
	token, _, err := s.IssueAccessToken(42, "u@x.test", true, "student")
	if err != nil {
		t.Fatal(err)
	}
	call := func() int {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		s.Middleware(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})).ServeHTTP(rec, req)
		return rec.Code
	}

	if got := call(); got != http.StatusOK {
		t.Fatalf("до блокировки: %d", got)
	}
	if err := s.MarkBlocked(ctx, 42); err != nil {
		t.Fatal(err)
	}
	if got := call(); got != http.StatusForbidden {
		t.Fatalf("после блокировки: %d, ожидали 403", got)
	}
	if err := s.ClearBlocked(ctx, 42); err != nil {
		t.Fatal(err)
	}
	if got := call(); got != http.StatusOK {
		t.Fatalf("после разблокировки: %d", got)
	}
}
